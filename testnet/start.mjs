// Starts a local atproto network: an in-memory PLC and one PDS with Spaces.
// Nothing else runs: no AppView, relay, Postgres, or Redis.
import { writeFile } from 'node:fs/promises'
import { TestNetworkNoAppView } from '@atproto/dev-env'

const port = (name) => {
  const value = Number(process.env[name])
  if (!Number.isInteger(value) || value < 1 || value > 65535) {
    throw new Error(`${name} must be a port number, got "${process.env[name]}"`)
  }
  return value
}

const network = await TestNetworkNoAppView.create({
  plc: { port: port('PLC_PORT') },
  pds: { port: port('PDS_PORT') },
})

const shutdown = async () => {
  await network.close()
  process.exit(0)
}
process.on('SIGINT', shutdown)
process.on('SIGTERM', shutdown)

// The PDS answers requests slightly before the network is fully set up, so the health check waits
// for this file as well.
await writeFile('/tmp/ready', '')
console.log(`ready: PLC ${network.plc.url}, PDS ${network.pds.url}`)
