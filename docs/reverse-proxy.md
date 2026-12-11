# Reverse proxy and the web UI

Cuearr listens on `http_addr` (Docker: `:8787`). Put TLS on the proxy. The process inside the image is user `cuearr` (uid 1000), not root.

## What is public

`GET /api/v1/health` does not require a login. It reports whether shntool and SQLite respond. It does not return paths, keys, or job data. Do not put the API key in a proxy access log.

## Session cookie

The session cookie `cuearr_session` is `HttpOnly` and `SameSite=Lax`. Set `CUEARR_COOKIE_SECURE=true` when the browser reaches Cuearr over HTTPS so the cookie is not sent on plain HTTP. The UI sends `X-Cuearr-Request: 1` on API calls. A session cookie alone cannot POST, PUT, or DELETE. An `X-Api-Key` client does not need that header.

Eight failed passwords from the same client address lock login for ten minutes. With **Trusted proxies** empty, that address is the TCP peer, so every browser behind one proxy shares one lock. Set **Trusted proxies** to the proxy's CIDR (for example `10.0.0.0/8`) and Cuearr reads `X-Forwarded-For` or `X-Real-IP` only from those peers. The forwarded list is taken from the right, skipping other trusted hops, so a client-supplied address to the left is not the lock key. Leave the list empty unless the proxy is yours and it overwrites those headers.

## Example

Proxy `https://cuearr.example` to `http://10.0.0.10:8787`. Forward the original host if you want absolute links, and leave the health check pointed at `/api/v1/health`.
