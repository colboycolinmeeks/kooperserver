# Security policy

## Supported versions

Security fixes are made for the latest release. Please upgrade to it before
reporting a problem.

| Version | Supported |
|---|---|
| 1.0.x (latest) | Yes |
| Earlier development builds | No |

## Reporting a vulnerability

Please **do not report security problems in public issues**. Instead, report
them privately, either way:

- with GitHub's **[Report a vulnerability](https://github.com/colboycolinmeeks/kooperserver/security/advisories/new)**
  form (the repository's **Security** tab), or
- by email to [support@colinmeeks.com](mailto:support@colinmeeks.com), with
  "Kooper Server security" in the subject.

Please include:

- the version (`ks --version`) and operating system;
- the options and `KS_` environment variables ks was started with;
- what the problem is and what an attacker could do with it;
- steps, a request (`curl` command) or a folder layout that reproduces it.

Kooper Server is maintained by one person in their own time, so there is no
guaranteed response time. You should hear back within a week. Once the
problem is confirmed, a fix will be released as soon as practical, and you
will be credited in the release notes unless you would rather not be.

## What counts as a vulnerability

Kooper Server is a **development** server: it serves a folder you choose to
your own browser. It is built so that nothing else can read your files
through it. Examples of things to report privately:

- a request reading a file outside the served folder, a hidden file
  (a name starting with `.`, other than `.well-known`) without `--all`, or a
  file behind a symlink that leads out of the folder without `--follow-links`;
- a web page on another site reading what ks serves, for example by DNS
  rebinding, with a host name that wasn't allowed with `--allow-host`;
- ks answering a method other than `GET` and `HEAD`, or changing a file;
- something being served before you chose a folder, or a folder other than
  the one you chose;
- a file or folder name reaching the terminal as an escape sequence, or
  injecting markup into the folder listing or the "nothing served" page;
- release downloads that don't match `SHA256SUMS`.

### By design

These are documented in the README's **Safety** section and are not
vulnerabilities:

- **What you serve can be read.** Everything in the served folder, apart
  from hidden files, can be read by anyone who can reach ks. That is what it
  is for.
- **`--host 0.0.0.0`** shares the site with your network, as asked.
  Anyone on the network can then read the served folder.
- **`--allow-host`** names, especially `*`, let those host names through
  the DNS-rebinding check, as asked.
- **`--follow-links`** and **`--all`** serve what they say.
- **Live reload** adds a `<script>` tag to HTML pages, and reserves URLs
  under `/__ks/`. `--no-reload` turns it off.
- **`KS_BROWSER`** runs the command you set to open the browser.
- **No HTTPS, no authentication.** ks is not a production server; don't put
  it on the internet. Use a tunnel with its own access control if you must
  share a site outside your network.
