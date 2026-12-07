# MyIF Capstone Backend - Tim 5-A

Backend Go dan PostgreSQL untuk proyek MyIF Capstone.

## Menjalankan secara lokal

1. Jalankan Docker Desktop/Docker Engine.
2. Salin `.env.example` menjadi `.env` dan ganti nilai contoh `DB_PASSWORD` serta `JWT_SECRET` untuk lingkungan lokal. Jangan commit `.env`.
3. Dari folder repo backend, jalankan:

   ```sh
   docker compose up --build
   ```

4. Buka `http://localhost:8109/healthz`. `{"status":"ok"}` berarti server dapat menjangkau PostgreSQL; `{"status":"unavailable"}` dengan status HTTP 503 berarti database belum dapat dijangkau.
5. Hentikan dengan `docker compose down`. Perintah `docker compose down -v` menghapus volume database lokal.

PostgreSQL hanya diikat ke `127.0.0.1`. Aplikasi di jaringan Compose mengakses database lewat `db:5432`. Migrasi yang berada di `db/migrations` dijalankan otomatis oleh PostgreSQL saat volume pertama kali dibuat.

## CORS

`CORS_ALLOWED_ORIGINS` berisi daftar origin frontend yang dipisahkan koma, misalnya `http://localhost:5173`. Origin lain tidak mendapat izin CORS. Tambahkan URL publik frontend setelah alamat deployment resmi tersedia.

## Deployment VPS

Untuk memenuhi BASE-10, Tim 5-A perlu mengakses VPS dosen. Minta prosedur akses serta port resmi kepada dosen/koordinator sebelum deploy. Setelah akses tersedia, siapkan `.env` di server menggunakan konfigurasi resmi, lalu jalankan:

```sh
docker compose up -d --build --wait
docker compose ps
docker compose logs -f app
```

Pastikan `APP_PORT` diizinkan untuk diakses frontend, `DB_BIND` tetap `127.0.0.1`, dan `CORS_ALLOWED_ORIGINS` berisi origin frontend yang benar. Jangan commit atau membagikan `.env`, password, maupun JWT secret.
