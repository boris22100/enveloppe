# 📋 Cahier de recette — Enveloppe v1.0

> **Objet** : validation de bout en bout d'Enveloppe sur une instance **Stalwart Mail Server** réelle, en conditions de production, avant le tag `v1.0.0`.
> **Méthode** : dérouler les scénarios dans l'ordre, cocher ✅/❌/⚠️, noter les observations. Chaque ❌ bloque la 1.0 ; chaque ⚠️ doit être tracé comme limite connue dans le CHANGELOG ou accepté explicitement.
> **Résultats** : à publier dans le Wiki et/ou une entrée `## [1.0.0]` du `CHANGELOG.md` avec la date et l'environnement de test.

---

## 1. Pré-requis

### 1.1 Environnement de test

| Élément | Valeur attendue | Vérifié |
| :--- | :--- | :--- |
| Stalwart Mail Server | Version récente, JMAP activé (`Mail`, `JSContact`, `JSCalendar`, Sieve RFC 9661) | ☐ |
| TLS | Certificat valide (Let's Encrypt ou CA privée de confiance) sur le webmail **et** Stalwart | ☐ |
| Enveloppe | Image `ghcr.io/boris22100/enveloppe:v1.0.0-rc*` (ou build local équivalent), exposée en HTTPS derrière le reverse-proxy | ☐ |
| `SESSION_SECRET` | 64 caractères hex (≠ valeur d'exemple) | ☐ |
| `ALLOWED_JMAP_SERVERS` | Restreint au domaine réel (pas de `*` en production) | ☐ |
| Comptes de test | Au minimum **2 comptes** (A = organisateur/testeur, B = destinataire) + 1 compte sans droits étendus | ☐ |
| Navigateurs | Un Chromium, un Firefox, un Safari (ou appareil mobile iOS/Android) | ☐ |

### 1.2 Réglages optionnels à tester

- ☐ OIDC configuré (Option A **CIMD** ou Option B client classique — cf. README)
- ☐ Client OAuth externe (Authentik / Keycloak / Pocket ID) si utilisé
- ☐ `manifest.webmanifest` et `/oauth-client.json` accessibles **sans authentification** derrière un éventuel portail SSO (Pangolin, Authelia…)

---

## 2. Déploiement & infrastructure

| # | Scénario | Étapes | Critère de réussite | Résultat |
| :-: | :--- | :--- | :--- | :--- |
| D1 | Démarrage propre | `docker compose up -d`, attendre 10 s | Conteneur `running` (pas de restart loop), page de login servie en HTTPS, badge de version correct en sidebar | ☐ |
| D2 | Sécurité conteneur | `docker inspect` | `read_only=true`, `no-new-privileges=true`, utilisateur non-root, image distroless sans shell | ☐ |
| D3 | Headers HTTP | `curl -I https://webmail...` (depuis l'extérieur) | Présence de `Content-Security-Policy` (sans `unsafe-inline` sur `script-src`), `Strict-Transport-Security`, `X-Frame-Options: DENY`, `nosniff`, `Referrer-Policy`, `Permissions-Policy` | ☐ |
| D4 | Redémarrage & persistance | `docker compose down && up -d`, recharger la session | La session survit (cookie + `SESSION_SECRET` conservés), aucune perte de données côté serveur Stalwart | ☐ |
| D5 | `PORT` configurable | Démarrer avec `PORT=9090` | Serveur à l'écoute sur 9090, log reflétant la vraie valeur ; défaut `8080` sans la variable | ☐ |
| D6 | Mise à jour | `docker compose pull && up -d` depuis une v0.10.x | Pas d'erreur au boot, version affichée mise à jour (injection dynamique), sessions préservées | ☐ |

## 3. Connexion & authentification

| # | Scénario | Étapes | Critère de réussite | Résultat |
| :-: | :--- | :--- | :--- | :--- |
| A1 | Détection OIDC | Saisir l'URL du serveur Stalwart sur la page de login | « OIDC détecté » (ou équivalent) s'affiche ; bouton de connexion SSO proposé | ☐ |
| A2 | Connexion OIDC + PKCE | Suivre le flux complet (redirect → consentement → callback) | Retour sur le webmail connecté, compte créé avec le bon label, **aucun** paramètre `code`/`state` visible dans l'URL finale | ☐ |
| A3 | Erreur OIDC invalide | Saisir une URL de serveur sans OIDC / refuser le consentement | Redirection avec message d'erreur compréhensible (`oidc_error`), pas d'écran blanc ni de crash | ☐ |
| A4 | Rafraîchissement de jeton | Connecté en OIDC, attendre l'expiration de l'`access_token` (ou simuler), puis naviguer | Requêtes transparentes (refresh automatique), pas de déconnexion forcée ni d'erreur 401 visible | ☐ |
| A5 | Repli basic auth | Créer un compte avec identifiant + mot de passe d'application | Connexion OK, découverte JMAP réussie, dossiers chargés | ☐ |
| A6 | Multi-comptes | Ajouter un 2e compte (OIDC et/ou basic), basculer entre les comptes | Les deux comptes coexistent, bascule sans mélange de données, couleurs/labels distincts | ☐ |
| A7 | Identifiants invalides | Saisir un mauvais mot de passe | Message d'erreur clair, **pas** d'indication de type « utilisateur ou mot de passe » qui leak l'existence du compte | ☐ |
| A8 | Cookie de session | Onglet dev → Application → Cookies | Cookie `jmap_vault` : `HttpOnly`, `Secure`, `SameSite=Lax`, valeur illisible (AES-GCM) ; même contrôle sur `enveloppe_oidc_tx` en cours de flux | ☐ |
| A9 | Déconnexion | Se déconnecter, puis « précédent » dans le navigateur | Accès impossible sans reconnexion, données d'écran non résiduelles | ☐ |

## 4. Messagerie

| # | Scénario | Étapes | Critère de réussite | Résultat |
| :-: | :--- | :--- | :--- | :--- |
| M1 | Chargement de la boîte | Se connecter, laisser la Inbox se charger | Dossiers corrects avec compteurs, messages triés par date décroissante, avatars/expéditeurs corrects | ☐ |
| M2 | Lecture HTML | Ouvrir un mail HTML riche (avec images externes + style) | Rendu fidèle dans l'iframe sandboxée, images distantes **bloquées par défaut** avec bandeau d'autorisation, liens `target=_blank` | ☐ |
| M3 | Sécurité du rendu | Envoyer un mail de test contenant `<script>alert(1)</script>` et un `onclick` | Aucune exécution de script (Vitest/Trivy l'assurent en CI — vérifier visuellement ici aussi) | ☐ |
| M4 | Thème du lecteur | Basculer *Auto / Clair / Sombre* dans l'en-tête du lecteur | Appliqué immédiatement au HTML sandboxé **et** au texte brut, choix mémorisé | ☐ |
| M5 | Menus contextuels | Clic droit sur un mail puis sur un dossier | Toutes les actions annoncées (Archiver, Supprimer, Lu/Non lu, Favori, Spam, Déplacer, Export .eml, Imprimer ; sous-dossier, Renommer, Supprimer) fonctionnent | ☐ |
| M6 | Réponse / Répondre à tous / Transférer | Utiliser les 3 actions (+ raccourcis `R`, `A`, `F`) | Citation automatique correcte, signature du bon compte, envoi vérifié dans Stalwart (Sent) | ☐ |
| M7 | Undo Send | Envoyer un mail, annuler dans le délai | Le mail n'atteint **pas** le destinataire, retour au composeur avec contenu intact | ☐ |
| M8 | Brouillons | Taper un mail, attendre l'auto-save (debounce), fermer l'onglet, rouvrir | Brouillon persisté côté JMAP, compteur Brouillons à jour, réouverture sans perte | ☐ |
| M9 | Pièces jointes | Envoyer puis recevoir un mail avec PJ (dont image inline `cid:`) | Upload OK, réception avec PJ téléchargeables, image `cid:` rendue inline | ☐ |
| M10 | Recherche locale + serveur | Filtrer (expéditeur/objet/aperçu/Non lus/PJ) puis lancer une recherche serveur | Filtres instantanés corrects ; recherche serveur renvoie les bons résultats au-delà du cache local | ☐ |
| M11 | Fils de discussion | Ouvrir une conversation multi-messages | Regroupement par `threadId`, navigation dans la conversation, réponse ciblée sur le dernier non lu | ☐ |
| M12 | Actions groupées | Sélectionner plusieurs mails → barre flottante → Archiver / Lu | Toutes les sélections traitées, compteurs à jour | ☐ |
| M13 | Outbox hors-ligne | **Couper le réseau** (devtools offline), envoyer un mail, rétablir le réseau | Badge hors-ligne affiché, mail mis en file, **envoyé automatiquement au retour en ligne**, disparaît de la queue | ☐ |
| M14 | Déplacer vers | Déplacer un mail vers un sous-dossier profond | Mail retiré du dossier source, présent dans la cible, compteurs cohérents | ☐ |

## 5. Calendrier (JSCalendar)

| # | Scénario | Étapes | Critère de réussite | Résultat |
| :-: | :--- | :--- | :--- | :--- |
| C1 | Création par clic | Cliquer sur une date (vue Mois) puis une tranche horaire (vue Semaine/Jour) | Modale pré-remplie au bon créneau, types Événement / Tâche / Anniversaire disponibles | ☐ |
| C2 | Invitation `.ics` (REQUEST) | Créer un événement avec participant B | B reçoit un mail avec `invitation.ics` en pièce jointe, `METHOD:REQUEST`, importable dans son agenda | ☐ |
| C3 | Mise à jour d'événement | Modifier heure/lieu d'un événement avec participants | Les participants reçoivent un ICS mis à jour avec `SEQUENCE` incrémenté, pas d'événement dupliqué chez B | ☐ |
| C4 | Annulation `.ics` (CANCEL) | Supprimer un événement avec participants | B reçoit `METHOD:CANCEL` + `STATUS:CANCELLED`, événement retiré de son agenda ; message d'erreur visible si l'envoi échoue | ☐ |
| C5 | Récurrences | Créer un événement quotidien/hebdo/mensuel/annuel | Affichage correct des occurrences dans les 3 vues, édition et suppression sans corruption | ☐ |
| C6 | Glisser-déposer | Déplacer un événement vers un autre jour/créneau | Déplacement persisté côté serveur, participants notifiés si applicable | ☐ |
| C7 | Tâches | Créer une tâche, basculer done/todo, filtrer | État persisté, filtre fiable | ☐ |
| C8 | Import/Export | Importer un `.ics` externe, exporter le calendrier (`.ics`/`.json`) | Import fidèle, export conforme RFC 5545, ré-importable | ☐ |
| C9 | Persistance de vue | Changer de vue (Mois/Semaine/Jour), F5 | La vue choisie est restaurée | ☐ |

## 6. Contacts (JSContact)

| # | Scénario | Étapes | Critère de réussite | Résultat |
| :-: | :--- | :--- | :--- | :--- |
| K1 | CRUD complet | Créer, modifier (crayon), supprimer un contact | Synchronisation Stalwart immédiate, pas de doublon ni d'orphelin | ☐ |
| K2 | Import/Export vCard | Importer un `.vcf`, exporter les contacts | Import fidèle (nom, emails, téléphones, notes), export ré-importable | ☐ |
| K3 | Clic pour composer | Cliquer sur l'adresse d'un contact | Fenêtre *Nouveau message* pré-remplie avec le bon destinataire | ☐ |
| K4 | Recherche | Chercher par nom / email (multi-mots) | Résultats pertinents et instantanés | ☐ |

## 7. Filtres Sieve (RFC 9661)

| # | Scénario | Étapes | Critère de réussite | Résultat |
| :-: | :--- | :--- | :--- | :--- |
| S1 | Règle visuelle | Créer une règle (condition sujet contient → fileinto), activer | Script généré correct, visible dans l'éditeur brut, actif côté Stalwart (test avec un mail réel) | ☐ |
| S2 | Round-trip parsing | Ouvrir un script Stalwart existant (avec `# Rule:`, `:mailboxid`, blocs `@metadata`) | Représentation visuelle fidèle, sauvegarde sans perte des annotations | ☐ |
| S3 | Éditeur brut | Écrire du Sieve manuellement, valider | Validation syntaxique auprès de Stalwart : erreur correctement remontée, script valide accepté | ☐ |
| S4 | Vacation | Activer le répondeur 7 jours, envoyer un mail au compte | Réponse automatique reçue par l'expéditeur, désactivation propre | ☐ |
| S5 | Multi-scripts | Gérer 2 scripts, activer/désactiver | Un seul script actif à la fois, bascule sans écrasement | ☐ |

## 8. Sécurité du compte

| # | Scénario | Étapes | Critère de réussite | Résultat |
| :-: | :--- | :--- | :--- | :--- |
| X1 | Changement de mot de passe | Via la vue Sécurité (ancien + nouveau mdp) | Changement effectif, déconnexion immédiate, reconnexion impossible à l'ancien mot de passe | ☐ |
| X2 | Mots de passe d'application | Créer, lister, supprimer un App Password (vue Sécurité) | Secret affiché une seule fois à la création, suppression effective côté Stalwart | ☐ |
| X3 | Restriction serveurs | Configurer `ALLOWED_JMAP_SERVERS=mail.mondomaine.fr` puis tenter un serveur hors liste | Connexion refusée avec message clair (anti-SSRF effectif) | ☐ |

## 9. PWA & notifications

| # | Scénario | Étapes | Critère de réussite | Résultat |
| :-: | :--- | :--- | :--- | :--- |
| P1 | Installation desktop | Installer depuis Chrome/Edge (desktop) | App installée, fenêtre dédiée, icônes correctes, version affichée | ☐ |
| P2 | Installation mobile | Installer sur Android/iOS | Installation OK, mode standalone, HTTPS requis respecté | ☐ |
| P3 | Cache hors-ligne | Couper le réseau, rouvrir l'app installée | Interface et données en cache servies, écran d'état hors-ligne clair | ☐ |
| P4 | Persistance IndexedDB | Vérifier `navigator.storage.persist()` actif (devtools) | Persistance accordée, cache survivant au redémarrage navigateur | ☐ |
| P5 | Push VAPID | Activer les notifications, envoyer un mail au compte (autre client) | Auto-découverte VAPID fonctionnelle, notification reçue app fermée | ☐ |
| P6 | Mise à jour du SW | Déployer une nouvelle version, rouvrir l'app | `autoUpdate` : nouvelle version prise en compte sans action manuelle | ☐ |

## 10. Compatibilité & qualité transverse

| # | Scénario | Étapes | Critère de réussite | Résultat |
| :-: | :--- | :--- | :--- | :--- |
| T1 | Navigateurs (cf. matrice) | Parcourir les parcours M1–M4, C1–C2 sur Chromium, Firefox, Safari | Rendu et comportement équivalents, pas d'erreur console bloquante | ☐ |
| T2 | Mobile responsive | Utiliser le webmail installé sur un téléphone | Layout utilisable, panels flottants, clic droit remplacé par une action accessible | ☐ |
| T3 | Clavier & a11y | Naviguer au clavier (Tab, raccourcis R/A/F), vérifier focus visible et libellés | Focus visible partout, ARIA cohérents, conformité Lighthouse ≥ 90 (contrôlé en CI, confirmer en prod) | ☐ |
| T4 | Thèmes | Basculer BoWiz / Sombre / Clair sur toutes les vues | Aucun texte illisible ni contraste cassé dans les 3 thèmes (y compris lecteur et modales) | ☐ |
| T5 | Sobriété | Mesurer RAM du conteneur (`docker stats`) et taille de l'image | Conforme aux métriques annoncées (~10 MiB RAM au repos, image < 12 Mo compressée (< 25 Mo locale), `dist/` < 2 MiB) | ☐ |
| T6 | Performance réseau | Charger l'app à froid puis à chaud | Assets statiques en cache immuable, gzip actif, pas de re-téléchargement des assets versionnés | ☐ |

---

## 11. Critères Go / No-Go pour la 1.0

**GO si :**
- ✅ 0 scénario ❌, y compris tous les scénarios de sécurité (A8, A9, M3, X1–X3)
- ✅ Tous les ⚠️ documentés comme limites connues (CHANGELOG / Wiki) et acceptés
- ✅ CI verte sur le tag candidat (race, govulncheck, Trivy 0 HIGH/CRITICAL, Lighthouse ≥ 90, budgets Green IT, SBOM + signature `cosign verify` valide)

**NO-GO si :**
- ❌ Un seul scénario de sécurité ou de perte de données (M8, M13, C3, C4, K1) échoue
- ❌ Une régression fonctionnelle par rapport à la v0.10.5 constatée en production

## 12. Traçabilité

| Champ | Valeur |
| :--- | :--- |
| Version testée | `v1.0.0-rc__` |
| Date de recette | ____-__-__ |
| Recetteur | ____________ |
| Instance Stalwart | ____________ (version : ______) |
| Navigateurs testés | ____________ |
| Résultat global | ☐ GO ☐ NO-GO |
| Scénarios ⚠️ reportés en limites connues | ____________ |
