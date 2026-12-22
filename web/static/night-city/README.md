# night-city 1.0.1

A small dark theme shared by personal tools: Tokyo Night colours, flat
see-through panels with thin square lines, and a pixel-art street at night. Plain
CSS and images: no build step, JavaScript, web fonts or external requests.

[DESIGN.md](DESIGN.md) describes the whole design: rules, colours, an example of
every component, and a prompt for an AI assistant.

## Use it

1. Copy this folder next to your other static files.
2. Link `night-city.css`, then your own stylesheet.
3. Put `class="nc"` on `<body>`.

It works under `default-src 'self'`: there are no inline styles or data URIs.

Keep your own layout and app-specific styles in your own stylesheet; they
always win, because the theme sits in a cascade layer.

## Update it

The original lives in the home-dashboard project. Do not edit a copy: change the
original, raise the version (here, in `DESIGN.md`, and twice in `night-city.css`),
and copy the folder again.
