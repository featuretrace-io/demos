import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

// npm run dev shows the page alone, with the APIs of the shop that Compose
// runs (SHOP=http://localhost:8081 when it is on another port).
const shop = process.env.SHOP ?? 'http://localhost:8080';

export default defineConfig({
  plugins: [react()],
  server: { proxy: { '/api': shop, '/config.json': shop } },
});
