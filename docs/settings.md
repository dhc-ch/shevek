# Settings

The Settings pages group AWX's settings by what they set up rather than by AWX's categories:
System, Sign-in with a page for each login method, Jobs, Logging, and Login page and UI. Each
row says what its setting does, with the setting's AWX name below it (click it to copy it). Changes
are kept from page to page until you save them, and Save writes each one to its AWX category
(`PATCH /api/v2/settings/<category>/`): the API, the `awx` CLI and the `awx.awx` collection see the
same categories and names as in AWX. A setting changed from its default is marked where it is,
with its default and a "Reset" link, which takes effect when you save. "Changed from default" lists
every one of them, with its value, its default and a link to where it is set. The search above the
menu (press `/`) finds a setting by its label, its AWX name or its help, and the command palette
(`Ctrl K`) finds settings too. Leaving the settings with changes not saved asks first, and so does
closing or reloading the tab; going from one settings page to another keeps them. The settings
AWX has but Shevek ignores are hidden:
the end of their page says how many, with a link that shows them, under "No effect in Shevek",
on every page until you hide them again. A link to one of them, or a change to one, shows them
too. Rows are labelled by what they do; the API keeps AWX's labels. The former addresses (`/settings/authentication`,
`/settings/github-org`...) lead to the new pages.

Sign-in starts with a card for each login method, those on first, with what each is set to; the
menu marks them too. A method is on as the server decides it: OIDC with a provider URL and a
client ID, LDAP with a server URI, SAML with an identity provider, GitHub, Google and Microsoft
Entra ID with a client ID and a secret. A method's page says whether it is on, and "Turn off…"
resets its settings. GitHub's six AWX categories are one form: github.com or GitHub Enterprise,
then any account, the members of an organization or those of a team, which pick the category it
saves to (`github`, `github-org`... `github-enterprise-team`). Each category keeps its own
settings, as in AWX, and the form names the others set up, which the login page offers too. Each
form shows what to give the provider, with a copy button, where the provider asks for it: the
callback URL before the client ID, OIDC's redirect URI once OIDC is on, and SAML's metadata URL
once the service provider's certificate is set.

To sign in with Microsoft Entra ID, use the OpenID Connect page, unless the settings come from
AWX. Its provider URL is your tenant's, `https://login.microsoftonline.com/<tenant ID>/v2.0`, so
only your tenant's accounts sign in, guests included, and Shevek checks the ID token. The
Microsoft Entra ID page is AWX's `azuread-oauth2`: the `common` tenant's v1 endpoints, which need
a multi-tenant app registration, and the display name as the username.

- **At each login** (`OIDC_PROMPT`) sets the authorization request's `prompt`. `select_account`
  shows Entra's account picker instead of signing in with the browser's current account. `login`
  asks for the password again, and `consent` shows the consent screen again. When it's not set,
  the provider decides.
- **Groups:** Entra's `groups` claim holds the groups' object IDs, not their names, and a user in
  more than 200 groups gets no `groups` claim at all. To map access by name, define app roles on
  the app registration, assign them to groups, and set `OIDC_GROUPS_CLAIM` to `roles`.

| AWX category | Page |
|---|---|
| `system`, `named-url` | System |
| `authentication` | Sign-in |
| `oidc`, `ldap`, `saml` | Sign-in: OpenID Connect, LDAP, SAML |
| `github`, `github-org`, `github-team`, `github-enterprise`, `github-enterprise-org`, `github-enterprise-team` | Sign-in: GitHub, a section each |
| `google-oauth2`, `azuread-oauth2` | Sign-in: Google, Microsoft Entra ID |
| `jobs` | Jobs: launch safety, secret lookups, limits and timeouts, content, execution, output and events |
| `logging` | Logging |
| `ui` | Login page and UI |

The pages are drawn from `ui/src/lib/settingsLayout.ts`, which places each setting on a page, in
a section, in order, with its label and its control. A setting it does not place is still shown,
under "Other settings" on its category's page. Tests keep the layout complete: `go run
./cmd/gendocs` writes the API's settings to `ui/src/lib/settings.generated.json` (a Go test fails
when it is out of date), and the layout's test fails when a setting with an effect is not
placed, is placed on a page that does not show its category, or when the layout names a setting
the API does not have.

Each kind of value has its control, and is saved in AWX's format:

- **Durations and sizes** are typed in a unit (minutes, hours, MiB...) and stored in seconds or
  bytes. The value that means none, such as 0 for "No limit" or -1 for any number of sessions, is
  a checkbox.
- **Secrets** (passwords, client secrets, private keys) show "Set" once set, never their value:
  Replace types a new one, Remove empties it on save. AWX's clients read them as `$encrypted$`.
- **Lists** are chips, or checkboxes when their items are known (the loggers sent to the
  aggregator). **Environment variables** and **LDAP connection options** are names and values;
  the options keep their numbers.
- **LDAP searches** are a base DN, a scope and a filter; a user search may have several, of which
  exactly one must find the user. **SAML's identity providers** and its organization by language
  are cards, its contacts and security small forms; the keys a form does not show are kept.
- **The logo** is an image file (GIF, PNG or JPEG), stored as a data URL. Callback URLs, the
  metadata URL and the installation's ID are read-only, with a copy button.

**Organization and team maps** are rows: what people join, who, as what, and what happens when
they no longer match. Add an organization or a team, then choose who gets each role: everyone
who signs in, these people (usernames, emails, or names matching a pattern such as
`/^ops-/i`), no one, or no change. In LDAP's maps, people are members of groups, given by
distinguished name, and organizations also have auditors. An organization map and its team map
are saved in AWX's format, without the options left at their default, so AWX's clients read
them unchanged. LDAP's superusers and auditors by group, and SAML's organizations, teams and
flags from attributes, are forms too.

**Try with a user**, under each login's maps, shows what signing in would give someone: give a
username, and an email (for LDAP, the groups the user is a member of, one distinguished name
per line; for SAML, its attributes, one `name = value` per line). The server evaluates the maps
as shown, unsaved edits included, with the code a login runs, and saves nothing. It answers with
the superuser and auditor flags, the roles granted and why, those left as they are, those taken
away if the user has them, and the organizations and teams that would be created. An existing
user's email is used when none is given. The API is `POST /api/v2/settings/maps/test/`, for
superusers: `login` is `default` (the maps OIDC uses), `github`, `github-org`, `github-team`,
`github-enterprise`, `github-enterprise-org`, `github-enterprise-team`, `google-oauth2`,
`azuread-oauth2`, `saml`, or `ldap`, `ldap1`... `ldap5`; `settings` holds the values not saved
yet, of that login's map settings only, checked as saving them would check them; `groups` and
`attributes` describe the user for LDAP and SAML.

**Test the connection** ends each LDAP server's section, OIDC's provider and SAML's identity
providers. It tries the settings as shown, unsaved edits included, and reports each step, up to
the first that fails, with why; nothing is saved, and no one is signed in.

- **LDAP** connects to each server URI in turn (with StartTLS when it is on) and binds as the
  bind DN, or anonymously. Give a username to also find the user, by the DN template or the user
  searches, which must find exactly one entry; read their groups; check the required and denied
  groups; and show their DN, name, email, groups, and what the maps would give them. Give their
  password too to check it, with a bind as the user, as at login.
- **OIDC** reads the discovery document at the provider URL, warns of scopes the provider does
  not list, and counts the signing keys of its `jwks_uri`. The client secret is not checked:
  providers answer a token request without a user in different ways.
- **SAML** checks that the service provider's certificate is valid and matches its private key.
  Then, for each identity provider, its certificate's dates (a warning 30 days before it
  expires), its metadata, and that its sign-in URL answers. The metadata is read from the URL
  given in the test, or else from the entity ID when that is a URL, as many identity providers
  serve it there; the entity ID, the signing certificate and the sign-in URL are compared with
  the settings. With neither, that step is skipped.

The API is `POST /api/v2/settings/connections/test/`, for superusers: `login` is `ldap`,
`ldap1`... `ldap5`, `oidc` or `saml`; `settings` holds the values not saved yet, of that login's
settings only (a secret left as `$encrypted$` is the saved one); `username` and `password` are
LDAP's user, and `metadata_urls` gives SAML's metadata URL by identity provider name. It answers
`ok` and the `steps`, each with its `step`, `idp` for SAML, `status` (`ok`, `warning`, `skipped`
or `failed`) and `detail`, and for LDAP the `user` found.

Only three settings with no effect, whose shape is free-form, are still JSON:
`OAUTH2_PROVIDER`, `SOCIAL_AUTH_SAML_SP_EXTRA` and `SOCIAL_AUTH_SAML_EXTRA_DATA`.
