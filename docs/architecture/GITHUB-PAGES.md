# Publishing the architecture site

The repository already has a GitHub Actions workflow at
.github/workflows/architecture-pages.yml. It publishes docs/architecture on
pushes to main when that folder changes, or when started manually. It uploads
the folder as a static site artifact; it does not build or deploy the backend.

## Enable GitHub Pages

In the repository, open **Settings → Pages**. Under **Build and deployment**,
choose **GitHub Actions** as the source. The workflow publishes index.html as
the site home page and includes the icons/ folder.

## Optional custom domain

Use a dedicated subdomain such as architecture.bflow-studio.com. Do not use
api.bflow-studio.com; that name belongs to the backend.

1. Set the custom domain in **Settings → Pages → Custom domain**.
2. Add the DNS record GitHub specifies. For a subdomain, this is normally a
   CNAME named architecture pointing to <owner>.github.io. If using Cloudflare,
   start with the proxy disabled (DNS only) while verifying the domain and
   HTTPS.
3. Add docs/architecture/CNAME with the domain on one line.
4. Push the file to main. Confirm GitHub verifies the domain, then enable
   **Enforce HTTPS** when available.

Follow the record and target shown by GitHub for this repository. Do not change
the API's A or CNAME record. DNS propagation and certificate issuance can take
time.

## Troubleshooting

- A 404 usually means Pages is not set to GitHub Actions, the workflow failed,
  or the project-site URL is missing the repository name.
- If the workflow does not start, confirm the workflow is on main and the
  changed paths match its paths filter.
- If icons are missing, confirm docs/architecture/icons/ is included in the
  artifact. index.html is designed to work without external dependencies.
- For a custom domain, check the DNS record and domain status in **Settings →
  Pages** before rerunning the workflow.
