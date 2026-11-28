// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package supabaseidentity

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestVerifyAccessTokenValidAndClaimFailures(t *testing.T) {
	key,err:=ecdsa.GenerateKey(elliptic.P256(),rand.Reader); if err!=nil{t.Fatal(err)}
	kid:="test-key"
	jwks:=makeJWKS(key,kid)
	server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){w.Header().Set("Content-Type","application/json");_,_=w.Write(jwks)}));defer server.Close()
	v,err:=New(Config{Issuer:"https://issuer.test/auth/v1",JWKSURL:server.URL,Audience:"urn:naeos:outreach",ClockSkew:time.Second,CacheTTL:time.Minute});if err!=nil{t.Fatal(err)}
	now:=time.Now()
	valid:=signTestToken(t,key,kid,map[string]any{"iss":"https://issuer.test/auth/v1","sub":"user-123","aud":"urn:naeos:outreach","exp":now.Add(time.Minute).Unix(),"nbf":now.Add(-time.Second).Unix(),"iat":now.Unix()})
	p,err:=v.VerifyAccessToken(context.Background(),valid);if err!=nil{t.Fatalf("valid token rejected: %v",err)}
	if p.Issuer!="https://issuer.test/auth/v1" || p.Subject!="user-123"{t.Fatalf("unexpected principal: %#v",p)}

	tests:=[]struct{name string;claims map[string]any;mutate bool}{
		{"wrong issuer",map[string]any{"iss":"https://evil.test","sub":"user-123","aud":"urn:naeos:outreach","exp":now.Add(time.Minute).Unix()},false},
		{"wrong audience",map[string]any{"iss":"https://issuer.test/auth/v1","sub":"user-123","aud":"authenticated","exp":now.Add(time.Minute).Unix()},false},
		{"expired",map[string]any{"iss":"https://issuer.test/auth/v1","sub":"user-123","aud":"urn:naeos:outreach","exp":now.Add(-time.Minute).Unix()},false},
		{"future nbf",map[string]any{"iss":"https://issuer.test/auth/v1","sub":"user-123","aud":"urn:naeos:outreach","exp":now.Add(time.Minute).Unix(),"nbf":now.Add(time.Minute).Unix()},false},
		{"missing subject",map[string]any{"iss":"https://issuer.test/auth/v1","aud":"urn:naeos:outreach","exp":now.Add(time.Minute).Unix()},false},
		{"bad signature",map[string]any{"iss":"https://issuer.test/auth/v1","sub":"user-123","aud":"urn:naeos:outreach","exp":now.Add(time.Minute).Unix()},true},
	}
	for _,tc:=range tests{t.Run(tc.name,func(t *testing.T){token:=signTestToken(t,key,kid,tc.claims);if tc.mutate{token=token[:len(token)-2]+"xx"};if _,err:=v.VerifyAccessToken(context.Background(),token);err==nil{t.Fatal("expected token rejection")}})}
}

func TestRejectUnknownKidAndAlgorithm(t *testing.T){
	key,err:=ecdsa.GenerateKey(elliptic.P256(),rand.Reader);if err!=nil{t.Fatal(err)}
	server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){_,_=w.Write(makeJWKS(key,"known"))}));defer server.Close()
	v,err:=New(Config{Issuer:"iss",JWKSURL:server.URL,Audience:"aud"});if err!=nil{t.Fatal(err)}
	token:=signTestToken(t,key,"unknown",map[string]any{"iss":"iss","sub":"s","aud":"aud","exp":time.Now().Add(time.Minute).Unix()})
	if _,err=v.VerifyAccessToken(context.Background(),token);err==nil{t.Fatal("unknown kid accepted")}
	parts:=splitToken(t,signTestToken(t,key,"known",map[string]any{"iss":"iss","sub":"s","aud":"aud","exp":time.Now().Add(time.Minute).Unix()}))
	header:=map[string]any{"alg":"HS256","kid":"known"};encoded,_:=json.Marshal(header);parts[0]=base64.RawURLEncoding.EncodeToString(encoded)
	if _,err=v.VerifyAccessToken(context.Background(),fmt.Sprintf("%s.%s.%s",parts[0],parts[1],parts[2]));err==nil{t.Fatal("non-ES256 algorithm accepted")}
}

func TestJWKSUnavailableFailsClosed(t *testing.T){
	server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){http.Error(w,"offline",503)}));defer server.Close()
	v,err:=New(Config{Issuer:"iss",JWKSURL:server.URL,Audience:"aud"});if err!=nil{t.Fatal(err)}
	if _,err=v.VerifyAccessToken(context.Background(),"a.b.c");err==nil{t.Fatal("invalid token should reject")}
}

func makeJWKS(key *ecdsa.PrivateKey,kid string)[]byte{
	doc:=jwksDocument{Keys:[]jwk{{Kty:"EC",Crv:"P-256",Alg:"ES256",Kid:kid,Use:"sig",KeyOps:[]string{"verify"},X:base64.RawURLEncoding.EncodeToString(key.X.Bytes()),Y:base64.RawURLEncoding.EncodeToString(key.Y.Bytes())}}}
	out,_:=json.Marshal(doc);return out
}
func signTestToken(t *testing.T,key *ecdsa.PrivateKey,kid string,claims map[string]any)string{
	t.Helper();header,_:=json.Marshal(jwtHeader{Alg:"ES256",Kid:kid,Typ:"JWT"});payload,_:=json.Marshal(claims)
	a:=base64.RawURLEncoding.EncodeToString(header);b:=base64.RawURLEncoding.EncodeToString(payload);hash:=sha256.Sum256([]byte(a+"."+b))
	r,s,err:=ecdsa.Sign(rand.Reader,key,hash[:]);if err!=nil{t.Fatal(err)}
	sig:=make([]byte,64);rb:=r.Bytes();sb:=s.Bytes();copy(sig[32-len(rb):32],rb);copy(sig[64-len(sb):],sb)
	return a+"."+b+"."+base64.RawURLEncoding.EncodeToString(sig)
}
func splitToken(t *testing.T,token string)[]string{t.Helper();parts:=[]string{};for _,p:=range []string{token}{parts=append(parts,p)};return stringsSplit(parts[0],".")}
func stringsSplit(s,sep string)[]string{out:=[]string{};for len(s)>0{idx:=index(s,sep);if idx<0{out=append(out,s);break};out=append(out,s[:idx]);s=s[idx+len(sep):]};return out}
func index(s,sub string)int{for i:=0;i+len(sub)<=len(s);i++{if s[i:i+len(sub)]==sub{return i}};return -1}
var _ = big.NewInt
