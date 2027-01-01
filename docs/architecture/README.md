# BFlow serverless architecture

index.html is the interactive diagram for this application checkout. It
supports light and dark themes, English and Spanish labels, accessible
tooltips, and the SVG assets in icons/.

Diagram colors indicate:

- Green: implementation exists in this repository; this does not prove an AWS
  deployment or production validation.
- Amber: pending, proposed, or without serverless parity.
- Gray: an existing or shared service during coexistence.

Legal is public and Contact requires JWT, matching the monolith. Polar uses a
Function URL; Wompi has been removed from the serverless scope. Subscription,
Gmail, and receipt/OCR code paths exist, but their live AWS integrations and
stage behavior remain unverified. The [central BFlow-Infrastructure stack](https://github.com/DiazzzDev/BFlow-Infrastructure/tree/main/stacks/serverless/production)
declares schedules disabled until cutover. Supabase is shared, and Flyway
remains with the monolith while both services coexist.

## Publishing

The [architecture-pages workflow](../../.github/workflows/architecture-pages.yml)
publishes this folder to GitHub Pages when it changes on main. Enable
**Settings → Pages → Build and deployment → GitHub Actions** in the repository.
See [GITHUB-PAGES.md](GITHUB-PAGES.md) for the current setup and custom-domain
notes.

This static site contains no secrets, stage data, or account identifiers.
Update its states and connections to match the application code and central
infrastructure before publishing.

## Asset credits

The icons/ folder keeps SVG assets from the monolith's architecture site
available to this copy. AWS Architecture Icons are from the AWS Q3 2026
package. GitHub and Cloudflare logos follow their respective brand guidance:
[AWS Architecture Icons](https://aws.amazon.com/architecture/icons/),
[GitHub brand](https://brand.github.com/foundations/logo), and
[Cloudflare logo](https://www.cloudflare.com/logo/).
