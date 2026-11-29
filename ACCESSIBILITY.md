# ♿ Déclaration d'accessibilité — Enveloppe

Enveloppe est un webmail destiné à être utilisé quotidiennement par des personnes
aux besoins très variés. L'accessibilité fait partie des objectifs du projet, au
même titre que la sobriété et la sécurité. Cette déclaration explique ce qui est
visé, ce qui est vérifié, ce qui ne l'est pas encore, et comment signaler un
obstacle.

## Priorités et objectifs

* **Cible : WCAG 2.2 niveau AA.** Il s'agit d'un objectif de conception, pas
  d'une conformité attestée : aucune évaluation complète indépendante n'a encore
  été conduite (voir « État des vérifications »).
* Les parcours prioritaires sont ceux de l'usage quotidien : lecture d'un
  message, rédaction et envoi, navigation dans les dossiers et fils de
  discussion, création d'un événement d'agenda, gestion des contacts.
* L'interface est **entièrement en français** ; les libellés, messages d'erreur
  et attributs ARIA sont rédigés avec le même soin que le reste de l'interface.

## État des vérifications

| Contrôle | État | Où |
| :--- | :--- | :--- |
| Audit Lighthouse Accessibility | Vérifié à chaque commit, seuil bloquant ≥ 90 | CI/CD (`docker.yml`), score visé 100/100 |
| `svelte-check` (0 erreur / 0 avertissement) | Vérifié à chaque commit | CI/CD |
| Contraste des couleurs (ex. `--env-faint` relevé pour WCAG AA) | Vérifié ponctuellement | v0.8.4 |
| Tests clavier complets (Tab, ordre de focus, pièges de modale) | **Partiel** — focus visible et libellés vérifiés manuellement, parcours exhaustifs non formalisés | Cahier de recette v1.0, scénario T3 |
| Tests avec lecteurs d'écran (NVDA, VoiceOver, Orca) | **Non réalisés à ce jour** | À conduire post-1.0 |

## Environnements pris en charge

* **Navigateurs** : Chromium/Chrome/Edge, Firefox, Safari (versions récentes,
  desktop et mobile) — cf. matrice de support du README.
* **Méthodes de saisie** : souris, clavier (raccourcis `R`, `A`, `F` pour
  Répondre/Répondre à tous/Transférer), tactile.
* **Technologies d'assistance** : aucune configuration spécifique n'a été testée
  à ce jour ; les retours d'utilisateurs de lecteurs d'écran sont
  particulièrement bienvenus.

## Limitations connues

* **Menus contextuels au clic droit** (emails, dossiers) : la plupart des
  actions sont accessibles par d'autres chemins (barre d'actions flottante en
  sélection multiple, boutons dans les vues), mais le clic droit lui-même n'est
  pas reproductible au clavier sur toutes les plateformes.
* **Interface uniquement en français** : aucune bascule multilingue en v1.0.
* **Mode hors-ligne (PWA)** : l'état hors-ligne est signalé visuellement ;
  sa vocalisation par les technologies d'assistance n'a pas été vérifiée.

## Signaler un obstacle d'accessibilité

1. Ouvrez une **issue GitHub** sur ce dépôt avec le libellé `accessibility`.
   Une capture d'écran est utile mais **jamais obligatoire** ; aucune
   divulgation de handicap n'est demandée.
2. Si possible, indiquez : la tâche que vous tentez d'accomplir, la page ou
   l'écran concerné, le comportement observé, votre navigateur, votre système
   d'exploitation et votre technologie d'assistance le cas échéant.
3. Si vous ne pouvez pas utiliser les issues, tout autre canal public du projet
   convient ; nous reprendrons le signalement en issue à votre place.

## Traitement des signalements

* Accusé de réception sous **7 jours**.
* Triage et qualification (obstacle, gravité, contournement éventuel) sous
  **30 jours**.
* Les obstacles confirmés sont suivis en issue avec le libellé `accessibility`
  et communiqués à la personne qui les a signalés, y compris pour vérifier la
  correction avant fermeture.

## Attentes envers les contributeurs (humains et agents de code)

* Toute modification d'interface doit passer `svelte-check` **sans
  avertissement** et le seuil Lighthouse Accessibility de la CI.
* Nouveaux éléments interactifs : libellés ARIA associés, focus visible,
  opérabilité au clavier.
* Changement de couleurs ou de tokens : respect du contraste WCAG AA.
* Modification d'un parcours majeur : le mentionner pour inclusion dans la
  prochaine mise à jour du cahier de recette (scénarios T1–T4).

## Responsabilité et maintenance

Cette déclaration est maintenue par le mainteneur du projet. Elle est mise à
jour à chaque évolution notable de l'accessibilité (vérifications conduites,
nouvelles limitations, corrections d'obstacles). Les suggestions d'amélioration
de la présente déclaration suivent le même chemin que les signalements
ci-dessus.
