# Changelog

Toutes les évolutions notables d'**Enveloppe** sont documentées dans ce fichier.
Le format s'inspire de [Keep a Changelog](https://keepachangelog.com/fr/1.1.0/) et le projet suit le [Gestionnaire sémantique de versions](https://semver.org/lang/fr/).

## [1.1.1] - 2026-12-22

### Sécurité & Toolchain
- **Montée en Go 1.27.5** (`backend/go.mod`, épinglage `golang:1.27.5-alpine` dans `Dockerfile` et workflows CI `.github/workflows/docker.yml`) corrigeant les vulnérabilités stdlib remontées par `govulncheck` (`GO-2026-7037` à `7052`).
- **CI TypeScript 7 / Svelte** : ajout de `@sveltejs/ts-content-mapper` et `svelte-check` en `devDependencies`, déclaration de `contentMappers` + `src/**/*.svelte` dans `frontend/tsconfig.json`, et passage de `tsc --noEmit --runExternalCode`.
- **Docker Compose** : liaison du port par défaut sur `127.0.0.1:8089:8080`.

### Observabilité & Diagnostic OIDC
- **Logs structurés (`log/slog`)** pilotés par `LOG_LEVEL` (`debug|info|warn|error`, défaut `info`) et `LOG_FORMAT` (`text|json`, défaut `text`).
- **Diagnostic Authentik → Stalwart en mode `debug`** : journalisation de la découverte OIDC, de la réponse d'erreur exacte du fournisseur sur `/token`, des claims JWT non sensibles (`iss`, `aud`, `scope`, `email`, `exp`) et de l'en-tête `WWW-Authenticate` + corps d'erreur renvoyé par Stalwart sur `/.well-known/jmap`, sans jamais journaliser de secrets ni de jetons.

## [1.1.0] - 2026-12-17

### Audit de sécurité complet (P0/P1/P2)
- **E1 (P0, critique — anti-SSRF)** : garde anti-DNS-rebinding via `net.Dialer.Control` refusant loopback, privé, link-local, CGNAT et ULA sur les deux clients HTTP sortants ; `ALLOWED_JMAP_SERVERS` désormais **obligatoire** (joker `*` et valeur vide refusés au démarrage) ; URLs de session (`apiUrl`, `downloadUrl`, `uploadUrl`, `eventSourceUrl`) épinglées à l'hôte JMAP validé à la création de compte, au callback OIDC et sur chaque transfert.
- **E2 (P0, haute — OIDC)** : endpoints `authorization_endpoint` et `token_endpoint` épinglés au hostname de l'issuer configuré ; hôte client validé contre la liste blanche avant toute découverte ou échange de jeton.
- **E3 (P1 — login CSRF)** : démarrage OIDC en **POST** uniquement (le GET répond 405) ; garde CSRF sur toute mutation `/api/*` (`Sec-Fetch-Site: same-origin`, `Origin` identique, ou corps `application/json`) ; frontend converti en POST formulaire même-origine.
- **E4 (P1)** : échec fatal au démarrage si `OIDC_CLIENT_SECRET` est renseigné sans `OIDC_ISSUER` (un secret global ne peut plus partir vers un token_endpoint découvert dynamiquement).
- **E5 (P1 — pixels de suivi)** : l'autorisation d'images distantes est réinitialisée à chaque changement de message dans le lecteur.
- **E6 (P1 — robustesse HTTP)** : `http.MaxBytesReader` par route (64 Ko comptes/sécurité, 10 Mo API JMAP, 25 Mo upload), `ReadTimeout` 120 s, `http.TimeoutHandler` 60 s hors SSE, limiteurs de débit token-bucket en mémoire sur `oidc/start`, `oidc/discover` et création de compte ; `X-Forwarded-For`/`X-Forwarded-Proto` honorés uniquement depuis `TRUSTED_PROXY_CIDRS` (première adresse non trusted en partant de la droite).
- **E7 (P2 — envoi)** : lecture des `methodResponses` (`error`, `notCreated`, non-création de la soumission) avec remontée de la vraie erreur serveur à l'utilisateur ; suppression du brouillon liée au succès de la soumission (`onSuccessDestroyEmail`) au lieu d'un `destroy` parallèle.
- **E8 (P2 — rédaction)** : destinataires multiples via un tableau d'`EmailAddress` JMAP (`parseRecipients`, séparateurs `,`/`;`, forme `Nom <adresse>`) ; « Répondre à tous » reprend l'expéditeur + To et Cc du message original, hors identités de l'utilisateur.
- **E9 (P2 — Sieve)** : l'éditeur visuel n'est autorisé que si `compile(parse(code)) === code` (`roundTripsIdentically`) ; sinon l'éditeur de code est forcé au chargement du script et à la bascule de mode — plus aucune perte silencieuse de règles (`not`, actions inconnues).

### Transverse
- Refus au démarrage des secrets d'exemple (`remplace_moi_…`, `changeme`, anciennes valeurs CI, etc.).
- Actions GitHub épinglées par SHA de commit et `permissions: contents: read` au niveau du workflow ; secrets CI générés à la volée (plus de valeur fixe dans l'historique).
- README corrigé : image `FROM scratch` (et non Distroless), Service Worker décrit comme relais réseau (pas de cache hors-ligne), documentation de `TRUSTED_PROXY_CIDRS`.

## [1.0.0] - 2026-12-01

### Version stable 1.0.0
- Validation complète de bout en bout sur instance **Stalwart Mail Server** réelle (60 scénarios du cahier de recette `v1.0` : 0 KO).
- **Messagerie JMAP** : multi-comptes, lecture HTML sandboxée (blocage images distantes, thème lecteur *Auto / Clair / Sombre*), fils de discussion, brouillons auto-sauvegardés, *Undo Send*, pièces jointes inline `cid:`, recherche locale et serveur, file d'envoi hors-ligne (*Outbox*).
- **Calendrier (JSCalendar) & Contacts (JSContact)** : vues Mois/Semaine/Jour, invitations et annulations `.ics` (RFC 5545), récurrences, glisser-déposer, tâches, import/export vCard et `.ics`.
- **Filtres Sieve (RFC 9661)** : éditeur visuel avec round-trip `@metadata`, éditeur brut avec validation serveur, répondeur *Vacation* et gestion multi-scripts.
- **Sécurité, Accessibilité & Sobriété** : authentification OIDC + PKCE (CIMD / client classique) et Basic Auth, sessions chiffrées AES-GCM (`HttpOnly`/`Secure`/`SameSite=Lax`), protection anti-SSRF (`ALLOWED_JMAP_SERVERS`), image Docker `FROM scratch` non-root (`0` CVE OS, SBOM + signature Cosign *keyless*), PWA hors-ligne avec Push VAPID, interface responsive desktop/mobile et déclarations `SECURITY.md` / `ACCESSIBILITY.md`.

## [0.10.8] - 2026-12-01

### Interface mobile & PWA
- Découplage complet entre le tiroir mobile (`navExpanded`) et le mode rétracté desktop (`railExpanded`) : le menu mobile affiche toujours ses libellés et dossiers, avec une largeur compacte (`w-56`) et une fermeture automatique au choix d'un dossier ou d'un compte.
- Suppression des appels externes vers `icons.duckduckgo.com` dans `SenderAvatar` (avatars locaux à initiales uniquement) et filtrage des requêtes cross-origin dans le Service Worker (`sw.ts`) afin d'éliminer les erreurs CSP en console et toute fuite de domaines expéditeurs.

## [0.10.7] - 2026-11-30

### Interface & Mobile (PWA)
- Passage de la barre latérale en tiroir (`drawer`) fixe avec fond sombre cliquable sous `768px`, fermée par défaut sur mobile.
- En-tête de messagerie compacté pour éviter tout débordement horizontal sur petit écran.
- Affichage 1 colonne sur mobile (liste des messages ou lecteur plein écran avec bouton *Retour aux messages*) et accès au menu `☰` depuis toutes les vues.

## [0.10.6] - 2026-11-30

### Sécurité & Infrastructure
- Passage de l'image Docker finale de `distroless/static-debian12` à `FROM scratch` (utilisateur non-root `65532:65532`, `ca-certificates` à jour et compilation Go avec `-tags timetzdata`) afin d'éliminer les alertes OS (`ca-certificates`/`tzdata`) sur Trivy (0 vulnérabilité).

### Documentation & Gouvernance
- Ajout de `ACCESSIBILITY.md` et `SECURITY.md` à la racine du dépôt.
- Ajout du cahier de recette `v1.0` (`docs/cahier-recette-v1.0.md`) et de la section *Transparence & démarche (IA)* dans le `README.md`.

## [Unreleased]

### Added
- **Déclaration d'accessibilité (`ACCESSIBILITY.md`)** : objectifs (cible WCAG 2.2 AA), état des vérifications (Lighthouse ≥ 90 en CI, `svelte-check`, contrastes), environnements pris en charge, limitations connues (clic droit non clavier, FR uniquement, hors-ligne), procédure de signalement d'obstacles et engagements de traitement. Conforme à la reconnaissance `ACCESSIBILITY.md` par GitHub (Community Standards).
- **Politique de sécurité (`SECURITY.md`)** : versions supportées, signalement privé via GitHub (Security → Report a vulnerability), engagements de délai (72 h / 7 j / 90 j), périmètre inclusif et exclusif (responsabilités de l'exploitant), bonnes pratiques d'exploitation, divulgation coordonnée.

### Changed
- **CHANGELOG** : ajout d'une section `[Unreleased]` permanente en tête de fichier.

## [0.10.5] - 2026-11-28

### Added
- **Port d'écoute configurable (`PORT`)** : `backend/main.go` lit désormais la variable d'environnement `PORT` (défaut `:8080`).
- **Attestation & signature d'image** : génération SBOM et signature Cosign *keyless* (OIDC GitHub) ajoutées au pipeline GHCR.

### Changed
- **Découpage de `CalendarView.svelte`** : extraction de `CalendarToolbar.svelte` et `CalendarGrid.svelte` pour améliorer la maintenabilité.
- **Typage strict JMAP** : suppression des 24 `any` dans `frontend/src/lib/jmap/` et ajout de `uid?: string` sur `JSCalendarEvent`.

## [0.10.4] - 2026-11-28

### Fixed
- **Injection dynamique de version (`APP_VERSION`)** : transmission systématique de `APP_VERSION` aux étapes de build Frontend (Vite) et Backend (Go `-ldflags`) dans le `Dockerfile` et `.github/workflows/docker.yml`, éliminant l'affichage `vdev`.

## [0.10.3] - 2026-11-28

### Added
- **Thème clair/sombre par message (`MailReader.svelte`)** : sélecteur *Auto / Clair / Sombre* dans l'en-tête du lecteur, appliqué aussi bien au contenu HTML sandboxé qu'au corps texte brut (`<pre>`).
- **Tests E2E Playwright (`frontend/e2e/critical-flows.spec.ts`)** : couverture des parcours critiques (messagerie + thème, calendrier, résilience hors-ligne / retour en ligne) exécutée face au binaire Go.

### Changed
- **TypeScript strict (`tsconfig.json`)** : activation du mode `strict` avec validation `svelte-check` (0 erreur, 0 warning), `tsc --noEmit` et `Vitest` (34 tests).

## [0.10.0] - 2026-11-27

### Added
- **Gouvernance pré-1.0** : création de `CHANGELOG.md`, formalisation du périmètre fonctionnel 1.0 (**100 % français**), de la matrice de support (Go, Node, navigateurs, Stalwart) et d'une section dédiée aux **limites connues et compromis de sécurité** dans `README.md` et le Wiki.

### Changed
- **Documentation & badges** : remplacement des sections empilées de versions et des badges de compteurs ponctuels dans `README.md` par des badges dynamiques liés à la CI/CD et aux releases GitHub.

## [0.9.4] - 2026-11-27

### Changed
- **Injection dynamique de version** : résolution dynamique de `APP_VERSION` (tag Git ou `frontend/package.json`) dans `.github/workflows/docker.yml`, transmission via `ARG APP_VERSION` et `-ldflags "-X main.appVersion=..."` dans le `Dockerfile`, et alignement des fallbacks (`0.9.4`).

## [0.9.3] - 2026-11-27

### Added
- **Tests d'intégration Go (`httptest`)** : couverture de `/api/jmap/session` avec cookie chiffré et serveur JMAP simulé, ainsi que `/api/auth/oidc/config` dans `backend/internal/httpapi/handlers_test.go`.
- **Budget bundle CI** : vérification automatique de la taille de `frontend/dist` (`<= 1500 KiB`) dans `.github/workflows/docker.yml`.

## [0.9.2] - 2026-11-27

### Added
- **Outbox hors-ligne persistante (`frontend/src/lib/outbox.ts`)** : mise en file d'attente des envois lorsque le réseau est indisponible, rejeu ordonné automatique au retour en ligne (`online`) et badge d'état hors-ligne / Outbox.
- **Barre d'actions flottante** : accès rapide en bas d'écran (*Archiver*, désélection `✕`) lors de la sélection multiple de messages.

## [0.9.1] - 2026-11-27

### Added
- **Mise à jour de contacts JSContact** : implémentation de `updateContact` via JMAP `ContactCard/set` (`update`) avec repli REST dans `frontend/src/lib/jmap/contacts.ts`.
- **Suggestions de destinataires** : autocomplétion `<datalist id="compose-to-suggestions">` dans le compositeur à partir des expéditeurs connus.

## [0.9.0] - 2026-11-27

### Added
- **Fils de discussion (`threadHelpers.ts`)** : ciblage automatique du dernier message non lu (`pickReplyTargetId`) lors d'une réponse et cumul des pièces jointes (`countThreadAttachments`).
- **Création d'événements récurrents (`CalendarView.svelte`)** : sélecteur de récurrence (*Aucune*, *Quotidienne*, *Hebdomadaire*, *Mensuelle*, *Annuelle*) et durée en minutes (`PTnM`).

## [0.8.0 - 0.8.9] - 2026-11

### Added
- **Architecture Backend modulaire** : découpage de `backend/main.go` en `internal/httpapi` (`router.go`, `handlers.go`, `middleware.go`, `oidc.go`) et blocage SSRF des adresses privées RFC 1918 (`ip.IsPrivate()`).
- **Messagerie & PWA avancées** : *Undo Send* avec délai d'annulation, brouillons automatiques JMAP avec debounce, images inline `cid:`, actions groupées, éditeur hybride de filtres **Sieve (RFC 9661)** et changement de mot de passe Stalwart.
- **Calendrier JSCalendar complet** : vues *Mois / Semaine / Jour*, glisser-déposer, édition complète d'événements, bannières d'invitation `.ics` interactives et bascule rapide des tâches (`done` / `todo`).
