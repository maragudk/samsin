# Diary: Dependabot alerts on the local test network

GitHub raised 54 Dependabot alerts, all for npm packages in `/testnet/package-lock.json`. That is the local test network: one Docker container with `@atproto/dev-env`, used only on a developer's machine, with made-up data. The goal was to clear the alerts without breaking the network, and then to have fewer of them to handle by hand.

Two sessions did this. The first cleared the alerts with a builder, while its lead worked on the prototype. Markus then asked for the Dependabot work to live in a session of its own, which did Step 2 and wrote this diary. Step 1 is written afterwards from that builder's report, not from memory.

## Step 1: Clear the alerts

**Author:** main (from the builder's report)

### Prompt Context

**Verbatim prompt:** Not available to this session. The handoff quotes only the later request to move the work: "I'd rather not pollute this session with the dependabot stuff".

**Interpretation:** Update what has a compatible patched version, prove that the network still works, and dismiss only what cannot be fixed, with a true reason. Markus had allowed the builder to dismiss alerts where needed.

**Inferred intent:** An alerts page where an open alert means something.

### What I did

The builder added npm `overrides` in `/testnet/package.json` for `undici`, `@aws-sdk/s3-request-presigner` (which brought in `fast-xml-parser`), `sharp`, `kysely`, and `nodemailer`, one commit each, and regenerated the lockfile. That fixed 53 alerts. It dismissed the last, #42 for `zod`, as a tolerable risk. The merge commit is `b6e006b`.

### Why

`@atproto/dev-env` 0.10.2 was already the newest release, and the version ranges in its tree allowed none of the patched versions. Each override applies only below the package that asks for the old version, and only while it asks for the old range, so it lapses when upstream moves on.

### What worked

One override at a time, with two fresh starts of the network and all 34 smoke checks after each. `npm audit` gave the same count as Dependabot, so progress could be measured before pushing. All npm commands ran in the Dockerfile's Node.js image, so nothing was installed on the machine.

### What didn't work

`zod` 4.6.7 for the whole tree. `make testnet-up` failed with `container samsin-testnet-testnet-1 exited (1)`, and the log had `TypeError: z.string(...).refinement is not a function` at `@atproto/oauth-provider/dist/request/request-uri.js:8`. There is no patched `zod` 3, hence the dismissal.

The first script for comparing mail between the two `nodemailer` versions failed with `TypeError: Cannot read properties of undefined (reading 'message')`, because some of the PDS's mail methods do not return the result. It then read the result from the transport.

### What I learned

An alert clearing is not the same as the code being gone. `@did-plc/server` has an old `kysely` built into its own files, and that is the copy it runs. The override removed only the separate one, which was never loaded. The flaw is in MySQL support, which the PLC does not use.

### What was tricky

The dev-env's index loads everything, so a package that is never used still has to load. Also, removing `overrides` does not bring the old versions back until the lockfile is regenerated, and until then `npm audit` looks clean.

### What warrants review

The `zod` dismissal. The flaw can be reached without logging in, but only from the machine itself. One 80 KB request took about 50 MB of memory, and the server stayed healthy. Many requests at once were not tried. The S3 code loads, but was not exercised.

### Future work

Look at the overrides and the `zod` dismissal again when a newer `@atproto/dev-env` is released.

## Step 2: Make the dev-env a development dependency

**Author:** main

### Prompt Context

**Verbatim prompt:** Do whatever works.

**Interpretation:** Yes to the question it answered: move `@atproto/dev-env` to the development dependencies, and merge to `main` if the network still passes its checks.

**Inferred intent:** Less noise from alerts, without Markus having to weigh the options.

### What I did

A sub-agent moved `@atproto/dev-env` to `devDependencies` in `/testnet/package.json`, regenerated `/testnet/package-lock.json`, and added `--include=dev` to `npm ci` in `/testnet/Dockerfile`. It explained the reason in `/docs/research/local-test-pds-2026-12-22.md`. I reviewed the diff, apart from the lockfile, where I relied on its comparison, and merged it as `0402827`.

### Why

GitHub has a preset rule, `Dismiss low impact issues for development-scoped dependencies`, which its documentation says is on by default for public repositories. The label is also accurate. The alternative was a custom rule for the lockfile's path, but that is a repository setting that cannot be seen in the code, and without a severity limit it could hide alerts that matter.

### What worked

Comparing all 538 lockfile entries before and after: no version, URL, or hash differed, and every entry is now marked `dev`. The network passed all 34 smoke checks on two fresh starts, and `make test` and `make lint-lexicons` passed. Soon after the push, GitHub listed the `zod` alert with the scope `development`.

### What didn't work

Nothing in the change itself failed. The diary did: I judged the change too small for one, did not say so, and wrote this only after Markus asked.

### What I learned

"Low impact" in the rule's name is about the type of flaw, not its severity. The rule matches a list of CWEs, and the documented criteria do not mention severity. CWE-770, the type of the high-severity `zod` alert, is on the list.

### What was tricky

Nothing beyond the above.

### What warrants review

Whether that rule is acceptable, since it can dismiss a high-severity alert without anyone looking. Whether it is enabled for samsin is not confirmed; the repository's Dependabot settings show it. No alert has been dismissed by it yet: #42 was dismissed by hand before the change.

### Future work

Alerts of other types will still stay open and need handling as in Step 1.
