# Rapport — Parties 5 à 8

## Partie 5 — Comptes et sessions

L'application propose une inscription et une connexion par adresse e-mail et mot de passe. Le mot de passe n'est pas enregistré en clair : un dérivé PBKDF2-HMAC-SHA256 avec sel aléatoire est stocké. Une session aléatoire est remise au navigateur dans un cookie HttpOnly et SameSite=Lax ; seule son empreinte est conservée en base avec une date d'expiration. Les routes de dépenses, statistiques et export sont protégées. Les requêtes SQL filtrent les dépenses par identifiant de compte.

## Partie 6 — Statistiques

La page `/stats` affiche les montants agrégés par catégorie et par mois, avec des barres proportionnelles au montant maximal de chaque série.

## Partie 7 — Validation et gestion des erreurs

Les montants, descriptions, dates et catégories sont validés côté serveur. Les erreurs de formulaire sont réaffichées à l'utilisateur. L'application journalise les requêtes, récupère les panics et ajoute des en-têtes de sécurité. Une page 404 dédiée est fournie.

## Partie 8 — Export et configuration

La route `/export.csv` génère un fichier CSV contenant les dépenses du compte connecté. L'adresse du serveur et le chemin de la base de données peuvent être configurés via les variables `APP_ADDR` et `DB_PATH`, lues depuis l'environnement ou un fichier `.env`.
