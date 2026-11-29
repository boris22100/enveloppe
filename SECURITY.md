# 🔒 Politique de sécurité — Enveloppe

## Versions prises en charge

| Version | État | Corrections de sécurité |
| :--- | :--- | :--- |
| `1.0.x` | ✅ Supportée | Oui |
| `< 1.0` (0.10.x et antérieures) | ❌ Non supportée | Non — mettre à jour |

## Signaler une vulnérabilité

**N'ouvrez pas d'issue publique pour une vulnérabilité.**

1. Utilisez le **signalement privé de vulnérabilités** de GitHub :
   onglet *Security* de ce dépôt → *Report a vulnerability*.
2. Si vous préférez, contactez le mainteneur par un canal privé et
   demandez la création d'un rapport privé.
3. Incluez si possible : description, impact estimé, étapes de reproduction
   (ou concept d'exploit), version de l'image concernée, configuration
   (`ALLOWED_JMAP_SERVERS`, OIDC/CIMD) si pertinente.

**Engagements :**
* Accusé de réception sous **72 h**.
* Évaluation et gravité (échelle CVSS) sous **7 jours**.
* Correctif ou atténuation sous **90 jours** pour les vulnérabilités
  `HIGH`/`CRITICAL`, coordination avec le rapporteur avant publication.

## Périmètre

**Concerné :**
* BFF Go (`backend/`) : endpoints `/api/*`, gestion de session, cookie chiffré
  AES-GCM, proxy JMAP (anti-SSRF, redirections), OIDC/PKCE/CIMD.
* Frontend Svelte (`frontend/`) : rendu d'emails HTML (DOMPurify + iframe
  sandboxée), stockage local (IndexedDB, `localStorage`), service worker.
* Image Docker (`Dockerfile`, distroless) et pipeline CI/CD.

**Hors périmètre (responsabilité de l'exploitant) :**
* Configuration de Stalwart Mail Server, du reverse-proxy et du TLS.
* Divulgation ou faiblesse de `SESSION_SECRET` côté exploitant.
* Choix de `ALLOWED_JMAP_SERVERS=*` en production (documenté comme compromis
  assumé dans le README — « Limites connues »).
* Compromission du navigateur ou de la machine de l'utilisateur final.

## Bonnes pratiques d'exploitation

* Exposez l'application **en HTTPS** (cookies `Secure`, OIDC, Service Worker
  en dépendent).
* Restreignez `ALLOWED_JMAP_SERVERS` à vos domaines réels.
* Générez `SESSION_SECRET` avec `openssl rand -hex 32` ; sa rotation
  déconnecte toutes les sessions (méthode de révocation documentée).

## Mesures intégrées (référence)

Sessions chiffrées AES-GCM (cookie `HttpOnly`/`Secure`/`SameSite=Lax`),
CSP sans `unsafe-inline` sur `script-src`, HSTS, blocage SSRF des adresses
privées et loopback, isolation conteneur (distroless non-root,
`read_only`, `no-new-privileges`), sanitisation des emails (DOMPurify +
CSP restrictive dans l'iframe), images signées **Cosign** (keyless) avec
**SBOM** attaché, et pipeline CI bloquant : `go test -race`,
`govulncheck`, `svelte-check`, Vitest, Trivy (`HIGH`/`CRITICAL`
bloquants), budgets Green IT et Lighthouse Accessibility.

## Divulgation coordonnée

Nous suivons une politique de divulgation coordonnée : le rapporteur est
crédité (s'il le souhaite) dans le correctif et les notes de version, et la
vulnérabilité est publiée après déploiement d'une version corrigée.
