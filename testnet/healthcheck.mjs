// Succeeds when the network is set up and both servers answer.
import { access } from 'node:fs/promises'

await access('/tmp/ready')
for (const url of [
  `http://localhost:${process.env.PLC_PORT}/_health`,
  `http://localhost:${process.env.PDS_PORT}/xrpc/_health`,
]) {
  const res = await fetch(url)
  if (!res.ok) throw new Error(`${url} answered ${res.status}`)
}
