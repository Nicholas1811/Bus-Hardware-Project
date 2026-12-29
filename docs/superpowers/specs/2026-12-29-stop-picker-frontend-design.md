# Bus stop picker: design

Status: built

## Why

Change the stop shown on the ESP32 bus display from a web page, from anywhere.
The page is also a way to learn Angular, so the code should stay small and readable.

## Goals

- Search bus stops by name, road or code, and click one to select it.
- Show which stop is selected now.
- Reachable from the web, over HTTPS.
- Dockerised, and deployed by the existing pipeline.

Not goals: user accounts, showing arrivals, server-side rendering.

It fails if strangers can change the stop, or if the ESP32 stops working.

## Page

- One Angular 22 app in `frontend/` with Angular Material: one component, no router.
- Signals hold the state. RxJS waits 250 ms after typing and drops outdated searches.
- Search starts at 2 characters. Clicking a result sends `POST /api/selection` with `BusCode`.

## Docker and hosting

    Web    -> Tailscale Funnel (HTTPS) -> 127.0.0.1:8081 -> nginx (page, password) -> Go API
    ESP32  -> Wi-Fi ------------------------------------------> 8080 ---------------> Go API

- The frontend is its own image, `bus-frontend`: Node 24 builds it and nginx serves it.
- nginx passes `/api` to the Go container, so page and API share one address and need no CORS.
- nginx refuses every `/api` call without the password in `APP_PASSWORD`. Reads need it too,
  because the selected stop hints at where the owner lives. The container does not start
  with a missing or short password.
- The page keeps the password in the browser and sends it in a header. A header, unlike a
  cookie, is not sent by other websites, so they cannot change the stop.
- Port 8080 stays open on Wi-Fi without a password, for the ESP32. It must never be public.
- `deploy.sh` deploys both images together and restores both if either is unhealthy.

## Backend

Search results are sorted by code and limited to 20.

## Approaches

| Approach | Trade-off | Decision |
|---|---|---|
| Separate frontend image | Keeps the two apart; deploy and rollback handle two images | Chosen by the owner |
| Page inside the Go image | One thing to deploy | Not chosen |
| Tailscale Funnel + password | Free, already uses Tailscale; we own a small password check | Builder's call |
| Cloudflare Tunnel + Access | Login handled by Cloudflare, but needs a domain | Can replace Funnel later |
| Tailscale Serve | Least setup, but only for devices on the tailnet | Does not meet "from the web" |
