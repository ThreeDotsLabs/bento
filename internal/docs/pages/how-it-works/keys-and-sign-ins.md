# Keys and sign-ins

> Where your API keys and plan sign-ins are stored, whether agents or their code can read them, who sends credentials to providers, and what Bento logs along the way.

Page: https://bento.threedots.tech/docs/how-it-works/keys-and-sign-ins/

## In short {#in-short}

Your Bento account keys never reach an agent, whether it runs in a sandbox or not. Instead, the agent receives a fixed placeholder string, and Bento’s proxy injects the real key outside the sandbox. The one exception is a Claude plan, where `claude` signs in directly where it runs.

| Account                                                                | What the agent holds                                  | Who holds the real sign-in               | Who sends it to the provider                                   |
| ---------------------------------------------------------------------- | ----------------------------------------------------- | ---------------------------------------- | -------------------------------------------------------------- |
| An API key (Anthropic, OpenAI)                                         | A placeholder                                         | Bento, on this Mac                       | Bento’s proxy                                                  |
| A gateway (OpenRouter, LiteLLM, or your own)                           | A placeholder                                         | Bento, on this Mac                       | Bento’s proxy, to the gateway address, for model requests only |
| A ChatGPT plan (Codex)                                                 | A placeholder                                         | Bento, in its own Codex home on this Mac | Bento’s proxy                                                  |
| A Claude plan (Claude Code)                                            | The sign-in itself                                    | `claude`, where the agent runs           | `claude`. Bento’s proxy forwards the request unchanged         |
| This Mac’s sign-in (the one `claude` or `codex` uses in your terminal) | Claude Code: the sign-in itself. Codex: a placeholder | `claude` or Codex, as in your terminal   | Claude Code: `claude`. Codex: Bento’s proxy                    |

Project secrets from `sandbox.secrets` are separate and have their own rules (*Secrets in a sandbox*). Bento’s MCP proxy adds MCP server credentials on the host, so the agent never holds them (*The MCP proxy*).

## Follow a request {#follow-a-request}

Choose an account and step through a model request from a sandbox on this Mac.



**On an API key**

* In the sandbox: **Agent (Claude Code)**. Holds a stand-in, `bento-puts-this-macs-sign-in-here`
* On your Mac: **Bento's proxy**. Holds the account's key
* Outside: **Anthropic's API**. Receives the key

1. Agent (Claude Code) → Bento's proxy: Model request, with the stand-in. The agent sends its model request through Bento's proxy, like all its HTTPS, with the stand-in where a key would go. The proxy's address carries this tab's own token, which tells Bento which tab is asking.
2. Bento's proxy: Checks the call. Bento's proxy opens the connection to `api.anthropic.com` with a certificate of Bento's own. It refuses four kinds of call on an agent's key: creating an API key, pairing a device, an organization's administration, and an organization's billing.
3. Bento's proxy: Puts the key where the stand-in is. Bento's proxy puts the account's key in place of the stand-in, in the `Authorization` or `X-Api-Key` header only.
4. Bento's proxy → Anthropic's API: Same request, with the key. Bento's proxy sends the request to the account's provider and nowhere else: `api.anthropic.com` for an API key, the gateway's address for a gateway.
5. Anthropic's API → Bento's proxy: Answer. The provider answers. If it refuses the key, Bento's proxy fetches the key again and retries once.
6. Bento's proxy → Agent (Claude Code): Answer. Bento's proxy passes the answer to the agent. The key never entered the sandbox, so nothing there can read it or use it elsewhere.

A model request on an API key or a gateway. The agent holds a stand-in, and Bento's proxy, outside the sandbox, puts the key in its place. While Bento is closed, Bento's daemon on this Mac does the same; in a remote environment, Bento's server there holds the key in its memory.



**On a Claude plan**

* In the sandbox: **Agent (Claude Code)**. Holds the plan's sign-in
* On your Mac: **Bento's proxy**. Holds no token
* Outside: **Anthropic's API**. Receives claude's own sign-in

1. Agent (Claude Code): Signs in itself. claude signs in on Bento's sign-in sheet, once for every sandbox on this Mac. Bento mounts the folder that holds the sign-in into the sandbox, writable, so code in the sandbox can read it.
2. Agent (Claude Code) → Bento's proxy: Model request, with claude's own sign-in. The agent sends its model request through Bento's proxy, like all its HTTPS. The request already carries claude's sign-in.
3. Bento's proxy: Adds nothing. Bento's proxy passes the request on as it came. It adds nothing, removes nothing and refuses nothing, and Bento holds no token of a plan.
4. Bento's proxy → Anthropic's API: Same request, unchanged. Bento's proxy sends the request to `api.anthropic.com`, the only host it opens for a plan.
5. Anthropic's API → Bento's proxy: Answer. The provider answers. Bento's proxy reads the plan's limits from the answer, for the usage meters.
6. Bento's proxy → Agent (Claude Code): Answer. Bento's proxy passes the answer to the agent.

A model request on a Claude plan. claude signs in itself where it runs, and Bento's proxy only passes the request on.

The placeholder is the same fixed string for every agent, so leaking it reveals nothing. Bento’s proxy identifies each tab using a separate per-tab token in the proxy URL.

## Where sign-ins are kept {#where-sign-ins-are-kept}

| Sign-in                                             | macOS                                                                                                      | Linux                                                                                                                                                                          |
| --------------------------------------------------- | ---------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| A pasted key                                        | Keychain, service `bento accounts`, one item per account                                                   | Desktop keyring via `secret-tool` (GNOME Keyring, KWallet, KeePassXC). On a machine without a keyring: `~/.local/share/bento/secrets.json` (mode `0600` in a `0700` directory) |
| A key from an environment variable, script, or file | Not stored. Bento reads the variable from your login shell, runs the script, or reads the file on this Mac | Same                                                                                                                                                                           |
| A ChatGPT plan signed in via browser                | Bento’s own Codex home under `~/.config/bento/codex-homes/`, where Codex renews it                         | Same                                                                                                                                                                           |
| A Claude plan (no sandbox)                          | `claude`’s own Keychain item                                                                               | `claude`’s own `.credentials.json`                                                                                                                                             |
| A Claude plan (sandboxes on this Mac)               | One folder per account under `~/.config/bento/claude-sessions/` (mode `0700`)                              | Same                                                                                                                                                                           |
| This Mac’s sign-in                                  | Where your terminal’s `claude` and `codex` store it. Bento never writes to `~/.codex`                      | Same                                                                                                                                                                           |

Bento writes keys to the macOS Keychain via standard input to `security`, so they never appear in process lists. If the Keychain is locked, Bento reports “The login Keychain is locked.” On Linux, Bento refuses to read `secrets.json` if other users have access to it until its permissions are `0600`.

## Keys by where the agent runs {#keys-by-where-the-agent-runs}

| Where the agent runs                                       | API key, gateway, or ChatGPT plan                                                                                         | Claude plan                                                                                         |
| ---------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------- |
| This Mac, no sandbox                                       | The agent holds a placeholder; Bento’s proxy adds the key                                                                 | `claude`’s sign-in on this Mac, as in your terminal                                                 |
| A sandbox on this Mac (Mac sandbox, Docker, or Private VM) | Same. The key stays outside the sandbox                                                                                   | One shared sign-in for all sandboxes on this Mac, stored in a folder those sandboxes can read       |
| A remote environment                                       | Bento sends the key to the Bento server on that machine. The server keeps it in memory only and adds it to requests there | `claude` signs in on that machine in a per-account folder. The sign-in never comes back to this Mac |
| This Mac, while Bento is closed                            | Bento’s background daemon on this Mac holds each running agent’s key in memory and adds it                                | Unchanged: `claude` holds it                                                                        |

Without a sandbox, the agent runs as your user, so the placeholder adds little protection because the agent can already read anything you can.

A remote environment is another machine where Bento’s server runs your agents. Bento only sends a key there after you approve it for that machine. The server never writes keys to files, logs, arguments, environment variables, or containers, and drops them from memory when it stops. Bento sends them again on the next connection.

A ChatGPT plan on a remote environment uses its own sign-in for that machine. You complete sign-in on this Mac in Bento’s sign-in sheet, and the remote server renews it. Bento never copies your local Codex sign-in there, because renewing the same token in two places signs you out everywhere.

## Claude Code, Codex and OpenCode {#claude-code-codex-and-opencode}

* Claude Code

  * With an API key, `claude` requests its key from Bento (`apiKeyHelper`), and Bento returns the placeholder `bento-puts-this-macs-sign-in-here`. `claude` still talks to Anthropic’s address over HTTPS through Bento’s proxy, which only intercepts connections to `api.anthropic.com`.
  * With a gateway, the placeholder is placed in `ANTHROPIC_AUTH_TOKEN`, and `ANTHROPIC_BASE_URL` points to Bento. Bento’s proxy forwards model requests to the gateway.
  * With a Claude plan, `claude` holds its own sign-in. `/login` and `/logout` remain managed by `claude` on every account.
  * `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`, `ANTHROPIC_BASE_URL`, and `CLAUDE_CODE_OAUTH_TOKEN` from your login shell never reach the agent.

* Codex

  * Every account uses a placeholder, including ChatGPT plans. Codex sends model requests to a Bento address containing the tab’s token. Bento’s proxy only accepts model requests and model listing there.
  * Codex starts in a private home directory with no `auth.json`. `OPENAI_API_KEY` and `CODEX_API_KEY` from your login shell never reach the agent.
  * Running Codex’s own sign-in or sign-out inside a tab has no effect. Bento handles those requests locally, and connections to `auth.openai.com` return 403 with the note: “signs in through bento with ‹account›; its own sign-out can’t change that.”

* OpenCode

  * OpenCode runs Anthropic and OpenAI models through your API key and gateway accounts (one per provider) using the placeholder `bento-puts-the-accounts-key-here`. Bento’s proxy ties each provider’s requests to its account and rejects requests sent to the wrong provider’s route.
  * **Claude plans can’t run OpenCode**, and ChatGPT plans aren’t available for it.
  * Other providers use OpenCode’s own sign-in (`/connect`), and Bento doesn’t track their spending. In a sandbox on this Mac, your OpenCode account (Zen, Go) works through Bento’s proxy with a placeholder.
  * OpenCode’s own API keys only enter sandboxes and remote environments when **Use in sandboxes and on remote environments** is turned on. Browser sign-ins (GitHub Copilot, ChatGPT) never leave this Mac.

## The Claude plan exception {#the-claude-plan-exception}

Bento respects each provider’s terms, which is why Claude plans and ChatGPT plans work differently. Earlier versions of Bento held Claude plan tokens directly, but Bento’s copy and `claude`’s own session drifted out of sync.

Now `claude` signs in once per environment: on this Mac, once for all sandboxes on this Mac, and once on each remote environment. The first agent started in a sandbox waits on a sign-in sheet for up to 10 minutes. Settings › Accounts shows a row for each environment with **Sign In…** and **Sign Out**. Bento only checks who is signed in by running `claude auth status`.

Because a Claude plan signs in inside the sandbox, code running there can read that sign-in, and all sandboxes on this Mac share it. For untrusted repositories, choose an API key account in Space Settings › Agent › Account.

![The sheet Sign in to Personal for sandboxes on this Mac, with claude auth login running in it.](/assets/docs/shots/how-it-works/keys-and-sign-ins/sign-in-sheet-sandboxes.webp)

The sandbox sign-in sheet states which sandboxes share the sign-in and that agents there can read it.

## Calls the proxy refuses {#calls-the-proxy-refuses}

Bento’s proxy checks every request carrying the placeholder before injecting the real key.

| Blocked action                                                  | Message returned to the agent                                                        |
| --------------------------------------------------------------- | ------------------------------------------------------------------------------------ |
| Creating an API key                                             | `bento doesn't let an agent's key be used for creating an API key (‹METHOD› ‹path›)` |
| Pairing a device                                                | Same, with `pairing a device`                                                        |
| Changing an organization (any write under `/v1/organizations/`) | Same, with `an organization's administration`                                        |
| Changing an organization’s billing                              | Same, with `an organization's billing`                                               |
| Anything other than a model request through a gateway           | `bento passes only the model's requests, not ‹METHOD› ‹path›`                        |
| Anthropic routes from a Codex tab                               | `bento: this tab has no Anthropic account through bento`                             |

The key is only inserted into the `Authorization` or `X-Api-Key` header, only for the account’s provider, and only over HTTPS (plain HTTP is allowed only to localhost for a local gateway). If the provider rejects a key, Bento’s proxy fetches the key again and retries once. If it still fails, Bento shows one notification per account listing every affected agent.

### Built to stop

* **Reading your API key in a sandbox**Only the placeholder is present: no environment variable, file, or folder inside the sandbox holds the real key.
* **Using your key somewhere else**Bento's proxy only attaches the key to requests going to the account's configured provider.
* **Making a new key with yours**The proxy blocks key creation, device pairing, and writes to organization settings or billing.
* **A key in a log or a process list**Keys never enter Bento's state files or logs, and Bento writes them to the Keychain via standard input.

### Not built to stop

* **Spending the account from inside**The placeholder works through Bento, so code the agent runs can send model requests through the proxy. Budgets cap how much an agent can spend.
* **A key you pass in yourself**Values from `sandbox.secrets` or `sandbox.env`, as well as OpenCode keys shared via the sandbox toggle, are real values inside the sandbox.

## Switch an agent’s account {#switch-an-agents-account}

| Account switch                                                                   | What happens                                                                                                                 |
| -------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------- |
| Claude Code or Codex, between API keys, gateways, and a ChatGPT plan on this Mac | The agent’s next request uses the new account without restarting. Any stream already in progress finishes on the old account |
| To or from a Claude plan                                                         | The agent restarts and resumes its conversation                                                                              |
| An OpenCode agent (any switch)                                                   | The agent restarts                                                                                                           |
| On a remote environment                                                          | The agent restarts, since the remote server receives the key at startup                                                      |
| Updating the key on the same account (re-pasted or rotated by a script)          | Running agents use the new key on their next request                                                                         |

You can switch accounts from the usage popup in the status bar, or an agent can propose a switch with the `move_to_account` tool. If an agent is mid-turn, Bento asks whether to switch **After This Turn** or **Now**. Bento never switches an agent’s account automatically.

Budgets and pace rules pause requests in the same proxy until you allow them to continue (*Accounts, usage and budgets*).

![The Claude Code usage popup: the Team row asks After This Turn or Now.](/assets/docs/shots/how-it-works/keys-and-sign-ins/move-when-turn-ends.webp)

Moving an active agent asks whether to switch now or after its current turn ends.

## What Bento reads and keeps {#what-bento-reads-and-keeps}

Model requests pass through Bento’s proxy in plaintext because the proxy adds the key. For Claude Code, the proxy intercepts only `api.anthropic.com` using a local CA generated on this Mac (`~/.config/bento/agents-ca`). All other hosts pass through untouched, including Claude’s sign-in hosts. Codex and OpenCode send their model requests directly to Bento’s local proxy address.

| Proxy behavior           | Details                                                                                                                                                                                               |
| ------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Reads from each response | Status code, model name, token counts, gateway-reported cost, plan rate limits, and error lines                                                                                                       |
| Writes                   | One line per response in `~/Library/Logs/bento/api.jsonl` (`~/.local/state/bento/api.jsonl` on Linux), plus eight weeks of hourly usage in `usage-record.jsonl`                                       |
| Never writes             | Prompts, response text, or keys                                                                                                                                                                       |
| Modifies in responses    | One case only: after a retry fails, an OpenAI 401 to a Codex agent becomes Bento’s own message, “‹account› needs a new sign-in: OpenAI refused it (…)”. Every other response passes through untouched |

## What we didn’t pick {#what-we-didnt-pick}

| Alternative                                                    | It would give                                                                                                                                                              | Why not                                                                                                                                                                                              |
| -------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| The real key in a variable, as in your terminal                | Simple setup with no proxy, and every tool the agent runs can find the key.                                                                                                | Any code the agent runs can read the key and exfiltrate it. Rotating a key would require restarting agents, and a sign-in "would be revoked at its next renewal while Claude Code kept the old one". |
| A Claude plan's token held by Bento and swapped in, like a key | No sign-in inside the sandbox, and one sign-in for every environment. Bento worked this way initially.                                                                     | Bento's copy and `claude`'s own session drifted out of sync. Plan sign-ins now stay with `claude` itself.                                                                                            |
| This Mac's own sign-in copied to a remote environment          | No need to sign in again on the remote machine.                                                                                                                            | ChatGPT and OpenCode sign-ins rotate tokens on renewal: "a copy that renews its token signs you out everywhere".                                                                                     |
| Docker Sandboxes' credential proxy                             | The same placeholder swap: the agent sees a sentinel, and a host proxy injects the credential after the request leaves a microVM. It also swaps custom host-bound secrets. | It requires `sbx login` with a Docker account, only supports Ubuntu 24.04 or newer with KVM on Linux, and its programmatic API is marked experimental.                                               |

## Check it yourself {#check-it-yourself}

* On this Mac, ask an agent on a gateway account to run `echo $ANTHROPIC_AUTH_TOKEN`. It prints `bento-puts-this-macs-sign-in-here`.
* Press `Cmd+I` (Ctrl+Shift+I on Linux) on an agent to open **Get Info**, then expand **Command**. Bento lists every environment variable it sets and why. Any variable whose name includes key, token, secret, password, or auth is masked as `••••`, and the `apiKeyHelper` line reads “the account’s key, asked of bento”.
* Open an account’s page in Settings › Accounts and click **What the Agent Gets…**. It summarizes what that account’s agents receive. Clicking **Test** beside it sends a one-word request, and “the key is never displayed”.
* Inspect `api.jsonl` to see the metadata Bento’s proxy logs for each response.

![What the agent gets for the OpenRouter account: no agent gets the key, sandbox or not.](/assets/docs/shots/how-it-works/keys-and-sign-ins/gateway-what-the-agent-gets.webp)

**What the Agent Gets…** on a gateway account confirms that agents only receive a placeholder, never the real key.

## Settings {#settings}

| Setting                          | In the app                                                                                 | Key                                                                                                                        |
| -------------------------------- | ------------------------------------------------------------------------------------------ | -------------------------------------------------------------------------------------------------------------------------- |
| An account on this Mac           | Settings › Accounts › Add Account…                                                         | `mac_account.*` (pasted keys, browser sign-ins, and Claude plans are added in the UI only)                                 |
| The account for new agents       | Settings › Accounts › Use for New Agents                                                   | `default_account.claude`, `default_account.codex`, `default_account.opencode.anthropic`, `default_account.opencode.openai` |
| A space’s account                | Space Settings › Agent › Account                                                           | `account` in `.bento/space.yml` or `.bento/space.local.yml`                                                                |
| A repository’s own account       | Space Settings › Agent › Account of this repository                                        | `accounts` (specifies how a script on your Mac fetches the key; never stores the key itself)                               |
| OpenCode’s API keys in sandboxes | Settings › Accounts › OpenCode's own sign-in › Use in sandboxes and on remote environments | `opencode.sign_in_in_sandboxes`                                                                                            |
