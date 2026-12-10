# Installing the sample addon on an instance

Two steps, and the second one is a click. The platform docs describe the model
under *Extend it → Installing addons*; this is the addon-side view.

1. **Deploy the workload** next to the platform — plain Kubernetes. The
   operator never prunes what it did not render, so the addon is safe there.

   Edit the one instance value in `sample-addon.yaml` (`OIDC_ISSUER`, used
   only by the authenticated endpoint) and the namespace in
   `kustomization.yaml`. If the platform's own Deployments carry
   `hostAliases` for the public hostname, copy that block onto this one — it
   means the cluster cannot resolve its own public name from inside.

   ```sh
   kubectl apply -k deploy/
   ```

   The addon comes up with no credentials and registers nothing. It serves a
   manifest at `/.well-known/zaentrum-capability.json` that *declares* what it
   contributes: an app with a console, one slot button, two CLI commands.
   Beside it, at `/.well-known/zaentrum-capability-v2.json`, the manifest of
   version 2 declares the same and what it adds to the apps: a group in
   search, two sections on a title's page, two pages and a page for one
   thing. A platform from the first release after `v0.6.5` reads that one;
   an older one reads the first. What a person keeps on the sample's pages is
   held in memory, so it runs as one replica, and a rollout replaces the pod
   rather than running two (`strategy: Recreate`).

2. **Install it in the portal:** settings → *addons* → address
   `http://sample-addon` → *install*. The platform reads the manifest and
   creates the app, the tile and the slot row, owned by the addon key. The
   response tells you what it created. On a platform that reads the manifest
   of version 2 the install's check also lists what the addon adds to the
   apps — where each goes, its title and what the addon is handed for it —
   and confirming the install approves what the check listed.

   Scripted, as an admin, that is two calls. The first is the check: it
   writes nothing, and answers what the addon adds to the apps (`adds`) and
   the hash of the manifest it read (`manifestSha256`):

   ```sh
   curl -X POST https://<instance>/api/portal/addons \
     -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
     -d '{"proxyUrl":"http://sample-addon","dryRun":true}'
   ```

   The second installs it and approves what that check listed, naming its
   hash:

   ```sh
   curl -X POST https://<instance>/api/portal/addons \
     -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
     -d '{"proxyUrl":"http://sample-addon","approveContributions":true,"manifestSha256":"<the hash the check answered>"}'
   ```

   `approveContributions` without the hash is refused (400), and so is an
   install that reads another manifest than the check did (409): neither
   installs or approves anything. Without `approveContributions` the addon is
   installed and what it adds to the apps waits for an admin's approval in
   settings → addons.

Then: the button appears on an empty search in chino, the console is at
`/portal/app/sample`, and `zae discover --url https://<your instance>` lists
`zae sample hello`. **Send Me a Notice** in the console puts a notice in the
bell in the portal's header, and in the apps.

**Upgrade** that changes the manifest: settings → addons → *refresh* (the same
call as install; rows are replaced, not merged). A refresh without
`approveContributions` approves nothing: a contribution that is new, or
handed more than before, waits; scripted, the same two calls approve it.

**Uninstall** is subtraction: settings → addons → *remove* deletes the app,
tile and rows; `kubectl delete -k deploy/` removes the workload. The core
shows no trace.
