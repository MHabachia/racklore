# Racklore hinter einem Reverse Proxy

Racklore braucht eine eigene (Sub-)Domain, Unterpfade wie `/wiki` gehen nicht. In der `.env`:

```dotenv
RACKLORE_BASE_URL=https://wiki.example.org
RACKLORE_TRUSTED_PROXIES=172.20.0.0/16
```

`RACKLORE_TRUSTED_PROXIES` ist die Adresse des Proxys **aus Sicht des Containers**, meist das gemeinsame
Docker-Netz (`docker network inspect <netz>`). Ohne diese Angabe zählt das Anmeldelimit alle Benutzer gemeinsam,
weil Racklore nur die Proxy-Adresse sieht. Trage nie ein Netz ein, aus dem auch Browser direkt zugreifen:
Diese könnten ihre Adresse sonst fälschen.

Das Caddy-Beispiel ist mit einem lokalen Zertifikat ausgeführt. Traefik und Nginx Proxy Manager sind nach deren Dokumentation beschrieben
und noch nicht mit echten Proxys getestet.

Für die Docker-Erkennung gibt es unter [erkennung/](erkennung/docker-compose.yml) eine Vorlage mit Socket-Proxy, siehe [Quellen einrichten](../docs/erkennung.md#docker).

## HTTPS erzwingen

Mit HSTS spricht ein Browser deine Domain nur noch über HTTPS an, auch wenn jemand `http://` eintippt. Schalte es erst ein, wenn HTTPS
zuverlässig läuft: Bis zum Ablauf der Frist gibt es kein Zurück. Racklore setzt den Header deshalb nicht selbst.

- **Caddy:** im Block der Domain `header Strict-Transport-Security "max-age=31536000"`
- **Traefik:** Label `traefik.http.middlewares.hsts.headers.stsSeconds=31536000`, dazu `traefik.http.routers.racklore.middlewares=hsts`
- **Nginx Proxy Manager:** unter „SSL“ den Schalter „HSTS Enabled“

## Caddy

```caddyfile
wiki.example.org {
	reverse_proxy racklore:8080
}
```

## Traefik

```yaml
services:
  racklore:
    networks: [proxy]
    labels:
      - traefik.enable=true
      - traefik.http.routers.racklore.rule=Host(`wiki.example.org`)
      - traefik.http.routers.racklore.entrypoints=websecure
      - traefik.http.routers.racklore.tls.certresolver=letsencrypt
      - traefik.http.services.racklore.loadbalancer.server.port=8080
networks:
  proxy:
    external: true
```

## Nginx Proxy Manager

Neuer Proxy Host: Schema `http`, Ziel `racklore`, Port `8080`. Unter „SSL“ ein Zertifikat wählen und „Force SSL“ einschalten.
