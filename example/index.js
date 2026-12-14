import path from 'node:path'
import express from 'express'
import multer from 'multer'
import pg from 'pg'
import { createClient } from 'redis'

const UPLOAD_DIR = process.env.UPLOAD_DIR || '/app/uploads'
const PORT = process.env.PORT || 3000

const db = new pg.Pool({ connectionString: process.env.DATABASE_URL })
const redis = createClient({ url: process.env.REDIS_URL })
// multer generates random filenames (no user input on disk paths)
const upload = multer({ dest: UPLOAD_DIR, limits: { fileSize: 10 * 1024 * 1024 } })
const app = express()

app.get('/', (req, res) => res.sendFile(path.join(import.meta.dirname, 'index.html')))

app.get('/files', async (req, res) => {
  const cached = await redis.get('files')
  if (cached) return res.set('X-Cache', 'HIT').type('json').send(cached)
  const { rows } = await db.query('SELECT id, name, size, created_at FROM files ORDER BY id DESC')
  await redis.set('files', JSON.stringify(rows), { EX: 60 })
  res.set('X-Cache', 'MISS').json(rows)
})

app.post('/upload', upload.single('file'), async (req, res) => {
  if (!req.file) return res.status(400).json({ error: 'file field missing' })
  await db.query(
    'INSERT INTO files (name, stored_as, size) VALUES ($1, $2, $3)',
    [req.file.originalname, req.file.filename, req.file.size]
  )
  await redis.del('files')
  res.redirect(303, '/')
})

app.get('/files/:id', async (req, res) => {
  const id = Number(req.params.id)
  if (!Number.isInteger(id)) return res.sendStatus(400)
  const { rows } = await db.query('SELECT name, stored_as FROM files WHERE id = $1', [id])
  if (!rows[0]) return res.sendStatus(404)
  res.download(path.join(UPLOAD_DIR, rows[0].stored_as), rows[0].name)
})

await redis.connect()
await db.query(`CREATE TABLE IF NOT EXISTS files (
  id SERIAL PRIMARY KEY,
  name TEXT NOT NULL,
  stored_as TEXT NOT NULL,
  size INTEGER NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
)`)
app.listen(PORT, () => console.log(`dev listening on :${PORT}`))
