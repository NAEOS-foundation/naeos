// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package cloud

import (
	"time"

	naeoserr "github.com/NAEOS-foundation/naeos/internal/errors"
)

type deployConfig struct {
	Provider       CloudProvider
	TempDirPrefix  string
	ResourceIDFunc func(name, resType string) string
}

func deployAdapter(a CloudAdapter, config *DeployConfig, dc deployConfig) (result *DeployResult, retErr error) {
	sm := NewStateManager()
	release, err := sm.AcquireOperationLock(config.Project, dc.Provider)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := release(); err != nil && retErr == nil {
			retErr = naeoserr.Wrap(naeoserr.ErrCloud, "failed to release cloud operation lock", err)
		}
	}()

	if err := sm.CheckDestroyPending(config.Project, dc.Provider); err != nil {
		return nil, err
	}
	if err := a.Validate(config); err != nil {
		return nil, err
	}

	planResult, err := a.Plan(config)
	if err != nil {
		return nil, err
	}

	tf, err := a.ExportTerraform(config)
	if err != nil {
		return nil, err
	}

	pool := GetDefaultPool()
	tr, pooled := pool.Get(config.Project, dc.Provider)
	if pooled {
		if err := tr.writeHCL(tf); err != nil {
			return nil, err
		}
		if err := tr.Apply(); err != nil {
			return nil, err
		}
	} else {
		workDir, err := TempWorkDir(dc.TempDirPrefix)
		if err != nil {
			return nil, err
		}
		tr = NewTerraformRunner(workDir)
		if r, ok := a.(interface{ SetRunner(CommandRunner) }); ok {
			_ = r
		}
		if runner := getRunner(a); runner != nil {
			tr.Runner = runner
		}
		if err := tr.Deploy(tf); err != nil {
			return nil, err
		}
		pool.Put(config.Project, dc.Provider, tr, true)
	}

	deployed := make([]DeployedResource, 0, len(planResult.Resources))
	for _, res := range planResult.Resources {
		deployed = append(deployed, DeployedResource{
			Name: res.Name,
			Type: res.Type,
			ID:   dc.ResourceIDFunc(res.Name, res.Type),
		})
	}

	result = &DeployResult{
		Provider:  dc.Provider,
		Resources: deployed,
		Terraform: tf,
		Status:    "deployed",
		Timestamp: time.Now(),
	}

	if err := sm.Save(&DeploymentRecord{
		Project:      config.Project,
		Provider:     dc.Provider,
		Environment:  config.Environment,
		Region:       config.Region,
		Resources:    deployed,
		TerraformDir: tr.WorkDir,
		Timestamp:    result.Timestamp,
		Status:       "deployed",
	}); err != nil {
		return nil, naeoserr.Wrap(
			naeoserr.ErrCloud,
			"provider deployment succeeded but deployment state could not be persisted; manual reconciliation is required",
			err,
		)
	}

	return result, nil
}

func destroyAdapter(a CloudAdapter, config *DeployConfig, provider CloudProvider, tempDirPrefix string) error {
	return destroyAdapterWithDependencies(a, config, provider, tempDirPrefix, GetDefaultPool(), NewStateManager())
}

func destroyAdapterWithDependencies(a CloudAdapter, config *DeployConfig, provider CloudProvider, tempDirPrefix string, pool *RunnerPool, sm *StateManager) (retErr error) {
	// Deploy and destroy share this exclusive lock. Keep it through provider
	// execution and state cleanup so neither operation can overlap the other.
	release, err := sm.AcquireOperationLock(config.Project, provider)
	if err != nil {
		return err
	}
	defer func() {
		if err := release(); err != nil && retErr == nil {
			retErr = naeoserr.Wrap(naeoserr.ErrCloud, "failed to release cloud operation lock", err)
		}
	}()

	// The durable marker remains until successful destroy cleanup, including
	// across process restarts. The transient operation lock is released on return.
	if err := sm.BeginDestroy(config.Project, provider); err != nil {
		return err
	}
	if tr, pooled := pool.Get(config.Project, provider); pooled {
		if err := tr.ApplyDestroy(); err != nil {
			// A failed destroy may have partially mutated provider resources. Do not
			// fall through to another Terraform invocation without reconciliation.
			return err
		}
		pool.Remove(config.Project, provider)
		if err := sm.Delete(config.Project, provider); err != nil && !naeoserr.Is(err, naeoserr.ErrNotFound) {
			return naeoserr.Wrap(naeoserr.ErrCloud, "destroy completed but deployment-state cleanup failed; project remains quarantined", err)
		}
		if err := sm.CompleteDestroy(config.Project, provider); err != nil {
			return naeoserr.Wrap(naeoserr.ErrCloud, "destroy completed but quarantine cleanup failed; project remains blocked", err)
		}
		return nil
	}

	record, err := sm.Load(config.Project, provider)
	if err != nil && !naeoserr.Is(err, naeoserr.ErrNotFound) {
		// A corrupt or unreadable state record is not evidence that no prior
		// provider effect exists. Fail closed instead of generating a new plan.
		return err
	}
	if err == nil {
		if record.TerraformDir == "" {
			return naeoserr.New(naeoserr.ErrCloud, "deployment state has no Terraform directory; refusing to regenerate destroy plan")
		}
		tr := NewTerraformRunner(record.TerraformDir)
		if runner := getRunner(a); runner != nil {
			tr.Runner = runner
		}
		if derr := tr.DestroyAll(); derr != nil {
			// Terraform may have completed some provider operations before failing.
			// Preserve the state and require a separate reconciliation decision.
			return derr
		}
		if err := sm.Delete(config.Project, provider); err != nil && !naeoserr.Is(err, naeoserr.ErrNotFound) {
			return naeoserr.Wrap(naeoserr.ErrCloud, "destroy completed but deployment-state cleanup failed; project remains quarantined", err)
		}
		if err := sm.CompleteDestroy(config.Project, provider); err != nil {
			return naeoserr.Wrap(naeoserr.ErrCloud, "destroy completed but quarantine cleanup failed; project remains blocked", err)
		}
		return nil
	}

	planResult, err := a.Plan(config)
	if err != nil {
		return err
	}
	if len(planResult.Resources) == 0 {
		return naeoserr.New(naeoserr.ErrValidation, "no resources to destroy")
	}

	tf, err := a.ExportTerraform(config)
	if err != nil {
		return err
	}

	workDir, werr := TempWorkDir(tempDirPrefix)
	if werr != nil {
		return werr
	}

	tr := NewTerraformRunner(workDir)
	if runner := getRunner(a); runner != nil {
		tr.Runner = runner
	}
	if err := tr.writeHCL(tf); err != nil {
		return err
	}
	if err := tr.DestroyAll(); err != nil {
		return err
	}

	if err := sm.Delete(config.Project, provider); err != nil && !naeoserr.Is(err, naeoserr.ErrNotFound) {
		return naeoserr.Wrap(naeoserr.ErrCloud, "destroy completed but deployment-state cleanup failed; project remains quarantined", err)
	}
	if err := sm.CompleteDestroy(config.Project, provider); err != nil {
		return naeoserr.Wrap(naeoserr.ErrCloud, "destroy completed but quarantine cleanup failed; project remains blocked", err)
	}
	return nil
}

func getRunner(a CloudAdapter) CommandRunner {
	switch v := a.(type) {
	case *AWSAdapter:
		return v.Runner
	case *GCPAdapter:
		return v.Runner
	case *AzureAdapter:
		return v.Runner
	default:
		return nil
	}
}
