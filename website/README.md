# SathSawari website

This React landing page describes the mobile app. The six Pick & Drop images and six carpooling images, each in light and dark, are self-contained SVG illustrations with fictional data, based on Compose layouts at be15178. Regenerate with `node scripts/render-previews.cjs /path/to/app`. The script reads colors, labels and fonts from the app. Layout changes require updating the templates. The How it works carpool image is the app’s findride.xml onboarding artwork exported as SVG. Bookings, chat and location sharing happen in the app. Passengers pay drivers or service owners directly.

## Local development

Use Node.js 22.12 or newer. Install the locked dependencies with `npm ci`, then run `npm run dev`.

Run `npm run build` to create the static site in `dist/`. Run `npm run preview` to check the build. Host the contents of `dist/` over HTTP or HTTPS. If sharing a domain with the app backend, preserve its existing routes for the API, shared links, terms, privacy policy and app association files.

## Updating the page

- Edit `content.js` for English, Urdu and Roman Urdu. Keep the service order in sync with the guide indexes in HowItWorks.
- Update the store links in `sathsawari.jsx`. The single download QR code and reservation banner use appLink in content.js.
- The app icon comes from the iOS app. See [illustration prompts](assets/illustrations.txt) for the generated artwork.

The December 2026 update follows the app's guest home, in-app guides, feature settings and ride screens at commit `be15178`. The Apple link uses the Pakistan store listing for app ID `6763230394`.

## Production

The Go backend serves this site. `services/website/` publishes the built `dist/` folder and answers `/available-rides`, `/available-services`, `/shared-ride` and `/contact-message`. The Dockerfile builds the site into the image, so a normal image build ships it. Outside Docker run `npm ci && npm run build` here, then restart the backend. The folder can be moved with `general.website_path` in the backend configuration. Without a built site the backend serves `docs/home.html` at `/`.

The contact form takes one message an hour from an address and from a phone number.

The API redirects share links to `/?page=…`. Services and ads are sent on to `/services/`; shifts, shift and seat requests and referrals get a page pointing to the app.

No token is needed in production. The `ride-feed.js`, `service-feed.js`, `contact-api.js` and `shared-ride.js` handlers are used only by `npm run dev` and `npm run preview`, which read RIDE_OPEN_TOKEN from .env.local. A change to what they return needs the same change in `services/website/`.

## Checks

Run `npm run build && node --test *.test.js`. After a release run `npm run check:seo` to verify the public pages, robots.txt, the sitemap and both feeds, and submit https://sathsawari.com/sitemap.xml in Google Search Console.
