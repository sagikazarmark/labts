# labts

`labts` starts iximiuz Labs playgrounds with Tailscale setup injected into the playground manifest.

## Install

```sh
go install github.com/sagikazarmark/labts@latest
```

## Tailscale OAuth Setup

Create a Tailscale tag for lab playground nodes, then create an OAuth client that can generate tagged auth keys for that tag. The recommended tag is `iximiuz-labs`.

OAuth is preferred because `labts` creates short-lived, ephemeral, preauthorized auth keys only when starting a playground. This avoids storing long-lived direct auth keys on disk and lets Tailscale ACL tags limit what playground nodes can do.

### Create The Tailscale Tag

In the Tailscale admin console:

1. Open **Access controls**.
2. Open the **Tags** tab
3. Select **Create tag**.
4. For **Tag name**, enter `iximiuz-labs`
5. For **Tag owner**, leave the field empty if only tailnet Owners, Admins, and Network admins should apply the tag. Otherwise, select the users, groups, or tags that should own it.
6. For **Note**, optionally enter `iximiuz Labs playground nodes`.
7. Select **Save tag**.

### Create The OAuth Client

In the Tailscale admin console:

1. Open **Settings** -> **Trust credentials**.
2. Select **Credential**.
3. Select **OAuth**.
4. For the credential description or name, enter `labts`.
5. Under operations/scopes, enable **Auth keys** with **Write** access. This grants the `auth_keys` scope.
6. Under tags for the credential, select `tag:iximiuz-labs`.
7. Select **Generate credential**.
8. Copy both the **Client ID** and **Client secret**. The secret is shown only once.

Do not grant broader scopes than `auth_keys` unless you use the same OAuth client for other automation.

Save OAuth settings:

```sh
labts config \
  --tailscale-client-id tskey-client-... \
  --tailscale-client-secret tskey-client-secret-... \
  --tailscale-tags iximiuz-labs \
  --tailscale-auth-key-expiry 30m
```

Show stored config with secrets redacted:

```sh
labts config
```

Example config at `~/.iximiuz/labctl/labts.yaml`:

```yaml
tailscale:
  client_id: tskey-client-...
  client_secret: tskey-client-secret-...
  tags:
    - iximiuz-labs
  auth_key_expiry: 30m
```

`--tailscale-tags` accepts comma-separated bare tag names or `tag:`-prefixed names. Tags are stored as bare names and sent to Tailscale as `tag:<name>`.

## Direct Auth Keys

Direct auth keys can be passed at start time, but `labts config --tailscale-auth-key ...` is rejected because direct keys are not stored by `labts`.

```sh
TAILSCALE_AUTH_KEY=tskey-auth-... labts start linux
```

```sh
labts start --tailscale-auth-key tskey-auth-... linux
```

Direct auth keys are useful for quick experiments, but they are riskier than OAuth-generated keys: they are often longer-lived, easy to leak through shell history or CI logs, and cannot be combined with generated-key tags or expiry settings.

## Start Playgrounds

Start a playground using stored config:

```sh
labts start docker
```

Use a custom manifest file:

```sh
labts start --file ./playground.yaml docker
```

The custom manifest is enhanced and sent to iximiuz Labs.

Select only specific machines for Tailscale setup:

```sh
labts start --tailscale-machines web,db docker
```

Set Tailscale MagicDNS host names per machine:

```sh
labts start --tailscale-hostnames web=lab-web,db=lab-db docker
```

Quiet mode prints only the created play ID:

```sh
labts start --quiet docker
```

`labts start` preserves `labctl playground start` behavior while injecting Tailscale setup before the play is created. It supports `--file`, `--quiet`, `--init-condition`, `--safety-disclaimer-consent`, `--as-free-tier-user`, `--backend`, `--open`, `--ssh`, `--ide`, `--machine`, `--user`, `--forward-agent`, `--skip-wait-init`, and `--with-port-forwards`, plus the `labts` Tailscale flags documented above.

## MagicDNS

`labts` only sets Tailscale node names with `tailscale up --hostname`. MagicDNS behavior is controlled in your Tailscale tailnet settings, not by `labts`.

## Init Task Ordering

`labts` injects generated setup tasks for Tailscale. If your own init tasks require Tailscale to be ready, explicitly depend on the generated setup task names in your manifest. `labts` does not automatically infer or rewrite dependencies for user tasks.
