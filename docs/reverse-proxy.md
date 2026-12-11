# Reverse proxy and the web UI

Cuearr listens on `http_addr` (Docker: `:8787`). Put TLS on the proxy. The process inside the image is user `cuearr` (uid 1000), not root.

## What is public

`GET /api/v1/health` does not require a login. It reports whether shntool and SQLite respond. It does not return paths, keys, or job data. Do not put the API key in a proxy access log.

## Session cookie

The session cookie `cuearr_session` is `HttpOnly` and `SameSite=Lax`. Set `CUEARR_COOKIE_SECURE=true` when the browser reaches Cuearr over HTTPS so the cookie is not sent on plain HTTP. The UI sends `X-Cuearr-Request: 1` on API calls. A session cookie alone cannot POST, PUT, or DELETE. An `X-Api-Key` client does not need that header.

Eight failed passwords from the same TCP address lock login for ten minutes. Behind a reverse proxy every browser shares the proxy's address, so the lock is per proxy connection, not per person.

## Example

Proxy `https://cuearr.example` to `http://10.0.0.10:8787`. Forward the original host if you want absolute links, and leave the health check pointed at `/api/v1/health`.
