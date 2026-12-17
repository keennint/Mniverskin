# Docs and playground page

The page is embedded into the binary (`go:embed`) and served by the API at `/`. There is no build step and no dependencies: edit the files in `static/` and restart the server.

- `index.html` holds the prose. The API description (types, parameters, routes) lives once, in `script.js`, and feeds both the docs tables and the playground.
- The "How it works (live)" tab calls `GET /trace/{player}` and `GET /providers`.
- The server sends `style-src 'self'`, so scripts must set styles through `element.style`, never inline `style` attributes.
- Set the API address with the header field or `?api=https://host`. Empty means same origin.
