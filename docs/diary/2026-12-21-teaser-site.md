# Diary: A teaser for samsin

A visitor to `www.samsin.org` learns in a few seconds what samsin is, why it is different, and that it is being built in the open, and can follow a link to the repository. One page. It is a teaser: the product does not exist yet, and the page must not pretend otherwise.

## Step 1: Build and check the teaser and Pages workflow

**Author:** maragubot (teaser-site builder)

### Prompt Context

**Verbatim prompt from the brief:** “A headline with the name, one sentence that says what it is, three or four short points drawn from the facts above, a line on status, and the link to the repository. That is all. Less is better than more.”

**Interpretation:** Give people a concrete reason to care about keeping a conversation when they change devices, apps, or models. Make the current state clear.

**Inferred intent:** Visitors should be able to follow the design work on GitHub before there is a prototype to try.

### What I did

I wrote the teaser in `/site/index.html`, with system fonts and light and dark colours in `/site/style.css`. Two overlapping sets of ellipses suggest minds together. The favicon in `/site/icon.svg` uses just two ellipses. The short error page in `/site/404.html` carries its own styles.

I added `/.github/workflows/pages.yml` to deploy only `/site/` on relevant pushes to main or manual dispatch. I checked the four official actions against GitHub’s current releases. The workflow uses checkout v7, configure-pages v6, upload-pages-artifact v5, and deploy-pages v5.

### Why

The repository link is visible immediately. The three points explain ownership, model choice, and public design. The AT Protocol gets one line at the bottom. Keeping the site in its own folder leaves working documents out of the Pages artifact.

### What worked

I ran `python3 -u -m http.server 48137 --directory site` and opened both pages from disk and over HTTP in WebKit. Both pages, the stylesheet, the favicon, and the repository returned 200 over HTTP or HTTPS. A separate local test served the error page at a nested URL with status 404. Both documents passed a strict html5lib parse. I checked the YAML with Ruby and PyYAML, including the triggers, permissions, concurrency group, and artifact path.

### What didn't work

The first release lookup in the sandbox, `for a in checkout configure-pages upload-pages-artifact deploy-pages; do gh api repos/actions/$a/releases/latest --jq '[.name,.tag_name,.html_url] | @tsv'; done`, returned `error connecting to api.github.com` and `check your internet connection or https://githubstatus.com`. It succeeded with network access.

The system Tidy from 2006 reported `line 20 column 3 - Warning: <main> is not approved by W3C` for `tidy -qe --new-blocklevel-tags 'header,main,footer,section' -utf8 site/index.html`. I used an HTML5 parser for the final check. The machine had no actionlint.

### What I learned

A separate SVG kept the light accent in one dark WebKit capture. Inlining the drawing and using `currentColor` made it match the headline across appearances. The lowest text contrast ratio measured was 6.89:1.

### What was tricky

On a missing nested path, the browser resolves relative links against that missing URL. The error page needs no local assets and links directly to the repository. The domain is already configured in Pages settings, so this workflow needs no CNAME file.

### What warrants review

I checked the layout at 320, 390, 769, and 1440 CSS pixels. The three reviewers found no serious issues. Two flagged the column gaps growing on very wide screens, so I tied them to the width of the content. Two flagged the missing favicon and colour scheme declaration on the 404. I embedded the icon there and verified that it matches the homepage icon. They also suggested a home link. I kept the repository link alone because a relative home link cannot resolve reliably at arbitrary depths under a subpath. Review the draft copy and the phone and desktop screenshots in both colour schemes before merging.

### Future work

After merge, check the first Pages run and the custom domain, including a missing nested URL. Update the status when the prototype becomes available.
