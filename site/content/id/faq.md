---
title: Pertanyaan yang Sering Diajukan
description: Pertanyaan umum tentang NAEOS, engineering control plane untuk AI coding agents, evidence, dan Golden Path.
---

<div class="faq-list">
<div class="faq-item"><button class="faq-question"><span>Apa itu NAEOS?</span><span class="faq-arrow">▾</span></button><div class="faq-answer"><p>NAEOS (Nusantara AI Engineering Operating System) adalah engineering control plane open-source untuk AI coding agents. NAEOS memberikan batas eksplisit antara intent engineering, specification, policy, execution terotorisasi, observation, evidence, dan independent verification.</p></div></div>

<div class="faq-item"><button class="faq-question"><span>Masalah apa yang diselesaikan NAEOS?</span><span class="faq-arrow">▾</span></button><div class="faq-answer"><p>AI coding agents dapat menghasilkan dan mengusulkan perubahan dengan cepat, tetapi tim engineering tetap perlu mengendalikan apa yang boleh dilakukan agent dan memiliki bukti tentang apa yang benar-benar terjadi. NAEOS menyediakan control boundary yang terstruktur untuk workflow tersebut.</p></div></div>

<div class="faq-item"><button class="faq-question"><span>Apa model control NAEOS?</span><span class="faq-arrow">▾</span></button><div class="faq-answer"><p>Model saat ini adalah: Specification → NEIR → Validation + Policy → Agent Intent → Authorized Execution → Observation → Evidence → Independent Verification. Batas utamanya adalah agent tidak memberikan authority kepada dirinya sendiri.</p></div></div>

<div class="faq-item"><button class="faq-question"><span>Apa itu Golden Path?</span><span class="faq-arrow">▾</span></button><div class="faq-answer"><p>Golden Path adalah jalur proof developer lokal yang reproducible untuk workflow control plane. Jalur evaluasi teknis adalah demo Public Control Plane → Golden Path → Reference Demo → Evidence → Independent Verification. P1.6–P1.10 menjadi urutan proof utama.</p></div></div>

<div class="faq-item"><button class="faq-question"><span>Apakah Public Control Plane menjalankan aksi nyata?</span><span class="faq-arrow">▾</span></button><div class="faq-answer"><p>Tidak. Demo publik mengevaluasi authorization request dan mencatat decision. Demo ini sengaja side-effect-free dan tidak menjalankan aksi produksi. Golden Path lokal dan verifier read-only P1.11 merupakan batas proof yang terpisah.</p></div></div>

<div class="faq-item"><button class="faq-question"><span>Apa yang ditambahkan P1.11?</span><span class="faq-arrow">▾</span></button><div class="faq-answer"><p>P1.11 menambahkan independent verifier CLI untuk EvidenceBundle yang telah diserialisasi. Verifier memeriksa binding identitas decision/execution dan integritas evidence tanpa mengevaluasi policy, menjalankan action, atau membutuhkan control plane live.</p></div></div>

<div class="faq-item"><button class="faq-question"><span>Apakah NAEOS sudah production-ready?</span><span class="faq-arrow">▾</span></button><div class="faq-answer"><p>NAEOS masih dalam pengembangan aktif dan tidak dipresentasikan sebagai layanan produksi yang siap digunakan secara umum. Public Control Plane adalah demo side-effect-free, Golden Path merupakan workflow lokal yang reproducible, dan P1.11 adalah verifier evidence read-only. Penggunaan produksi memerlukan validasi terpisah atas deployment, persistence, security, observability, recovery, dan integrasi provider.</p></div></div>

<div class="faq-item"><button class="faq-question"><span>Apakah NAEOS open source?</span><span class="faq-arrow">▾</span></button><div class="faq-answer"><p>Ya. NAEOS menggunakan Apache License 2.0. Kontribusi dikelola melalui proses contribution berbasis DCO di repository.</p></div></div>

<div class="faq-item"><button class="faq-question"><span>Bagaimana cara mengevaluasi NAEOS?</span><span class="faq-arrow">▾</span></button><div class="faq-answer"><p>Mulai dari demo Public Control Plane yang side-effect-free, lalu jalankan Golden Path dan Reference Demo dari fresh checkout. Periksa evidence yang dihasilkan dan verifikasi secara independen. Ini adalah jalur evaluasi teknis yang direkomendasikan.</p></div></div>
</div>