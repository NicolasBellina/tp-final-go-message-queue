# Guide d'explication du TP

## Ce que représentent les processus

Dans ce TP, les processus sont des fonctions lancées avec `go`, donc des goroutines dans un même programme. Les channels Go leur permettent de communiquer. Ce n'est pas une communication réseau entre exécutables séparés.

`premier_proc` correspond à un producteur, `parser` à un consommateur et `tueur` à un contrôleur de cycle de vie. La queue les découple : le producteur peut déposer plusieurs messages pendant que le consommateur est occupé.

## Pourquoi deux dictionnaires de messages ?

La map `pending` de l'émetteur conserve le contenu qu'il a envoyé jusqu'à sa confirmation. La map `pending` de la queue conserve seulement la corrélation entre identifiant, émetteur et destinataire. Ce sont deux responsabilités différentes. Le parseur renvoie un destinataire vide : seule la queue sait à qui retourner le résultat.

## Pourquoi reflect.Select ?

Un `select` ordinaire décrit à l'avance chacun des channels observés. Ici, `AddProcess` peut ajouter des processus pendant l'exécution. `reflect.Select` permet de reconstruire les branches d'écoute pour les processus actuellement inscrits. Il attend soit une inscription, soit un message d'un processus, soit un destinataire prêt à lire, soit une annulation globale.

Les `in` et `out` sont non bufferisés, mais chaque processus dispose d'un slice FIFO détenu par la queue. C'est ce slice qui fournit le tampon asynchrone. La queue ne fait pas un envoi bloquant direct dans le `in` d'un parseur occupé.

## Qui ferme les channels ?

Chaque processus ferme son `out` via `defer close(out)`. La queue observe cette fermeture, retire le processus et ferme son `in`. L'annulation globale arrête les producteurs via leur contexte avant d'attendre leur fin. Le programme attend les trois goroutines avec un `sync.WaitGroup`.

Ne pas fermer un `in` depuis un processus : la queue pourrait encore tenter d'y livrer un message.

## Démonstration conseillée

1. Lancer `./run.sh -interval 1s -duration 11s` et montrer les dix objets de l'annexe.
2. Montrer les confirmations et la taille de la map en attente dans les logs.
3. Lancer `./run.sh -scenario bad-json -interval 200ms -duration 2s` : le deuxième JSON contient une virgule finale et le parseur renvoie son erreur.
4. Lancer `./run.sh -scenario unknown-target -interval 200ms -duration 2s` : le deuxième message cible `absent` ; c'est la queue qui renvoie l'erreur.
5. Montrer que `kill` arrête les processus puis que `main` termine.
6. Facultatif : lancer `./run.sh -web` pour expliquer visuellement le trajet et inspecter les enveloppes.
7. Lancer `./run.sh --test` pour vérifier la concurrence et les erreurs.

## Points à pouvoir expliquer

- Une goroutine est une tâche concurrente ; un channel synchronise les transferts.
- `map[string]any` accepte des valeurs JSON de types différents. Les nombres décodés dans `any` deviennent des `float64`.
- `json.RawMessage` conserve chaque objet de l'annexe comme texte JSON pour l'envoi.
- Les identifiants de message permettent de faire correspondre des réponses potentiellement reçues dans un ordre différent.
- Un JSON syntaxiquement correct n'est pas forcément un objet : le parseur refuse aussi les tableaux et `null`.
- L'enregistrement utilise une réponse dédiée pour rendre le résultat observable et éviter les accès concurrents aux maps.
- Le protocole ne retransmet jamais un message et ne le fait jamais expirer. Un consommateur qui reste connecté mais ne répond pas conserve donc sa corrélation en attente.
