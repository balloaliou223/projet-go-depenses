# Suivi des dépenses personnelles — Parties 1 à 8

Application web pédagogique en Go avec SQLite.

## Fonctionnalités

- Parties 1–2 : serveur HTTP, pages d'accueil et interface de gestion.
- Parties 3–4 : stockage SQLite, création/modification/suppression des dépenses, catégories et filtres par catégorie et dates.
- Partie 5 : inscription, connexion, déconnexion, sessions stockées en base et accès isolé aux dépenses de chaque compte. Les mots de passe sont stockés sous forme de dérivés PBKDF2-HMAC-SHA256 salés (jamais en clair).
- Partie 6 : statistiques sous forme de barres, par catégorie et par mois.
- Partie 7 : validation côté serveur, pages d'erreur, journalisation, récupération de panics et en-têtes de sécurité.
- Partie 8 : export CSV et configuration par variables d'environnement / fichier `.env`.

## Lancer l'application

Prérequis : Go 1.22 ou plus récent.

```powershell
go mod tidy
go run .
```

Puis ouvrir http://localhost:8080 et créer un compte.

## Configuration

Copier `.env.example` vers `.env`, puis modifier si nécessaire :

```env
APP_ADDR=:8080
DB_PATH=expenses.db
```

Le fichier `.env` et les fichiers SQLite sont ignorés par Git.

## Migration depuis les parties 1 à 4

Au démarrage, les migrations créent la table des comptes et des sessions et ajoutent `user_id` à la table `expenses` si la colonne n'existe pas encore. Les anciennes dépenses sans propriétaire sont attribuées au premier compte créé, afin de ne pas perdre les données déjà saisies.

## Routes principales

- `/register` : inscription
- `/login` : connexion
- `POST /logout` : déconnexion
- `/expenses` : liste et filtres (connexion requise)
- `/stats` : statistiques (connexion requise)
- `/export.csv` : export CSV (connexion requise)

## Note de déploiement

Cette version est configurée pour une exécution locale en HTTP. Pour un déploiement public, utiliser HTTPS et activer l'attribut `Secure` du cookie de session, ajouter une protection CSRF et définir une politique de sauvegarde de la base SQLite.
