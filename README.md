# Canal — TP final Go

File de messages asynchrone entre trois goroutines, réalisée pour le TP final de langage Go ESGI. Le programme console répond au sujet ; l'interface web est une démonstration facultative qui utilise le même moteur.

## Utilisation de l’intelligence artificielle

J’ai utilisé l’intelligence artificielle pour m’accompagner sur plusieurs aspects de ce TP, notamment la résolution de problèmes techniques et les tests ainsi qu'une partie de la documentation.

## Lancer le projet

Aucune dépendance Go externe, aucune base de données, aucun npm à installer.

```sh
git clone https://github.com/NicolasBellina/tp-final-go-message-queue.git
cd tp-final-go-message-queue
./run.sh
```

`run.sh` utilise Go s'il est installé. Sinon, il télécharge une distribution officielle vérifiée par SHA-256 dans `.tools/` du projet (macOS ou Linux, Intel ou ARM). Aucun droit administrateur nécessaire. Avec Go 1.24 ou plus récent, `go run .` fonctionne directement.

Par défaut, `premier_proc` envoie un objet JSON toutes les 3 secondes. Après 15 secondes, le tueur envoie `kill` aux trois processus. `Ctrl+C` permet aussi d'arrêter l'application.

### Interface web bonus

```sh
./run.sh -web
```

Ouvrir <http://127.0.0.1:8080>. Le bouton « Lancer la démonstration » démarre de vraies goroutines et de vrais channels Go. Les événements affichés viennent du moteur, via `/api/state`. Les démonstrations web sont accélérées : un message toutes les 600 ms, puis arrêt à 8 secondes. L'état et l'historique vivent uniquement en mémoire. Le serveur reste disponible pour relancer un scénario.

Trois scénarios sont proposés : échange réussi, JSON invalide au deuxième message, destinataire absent au deuxième message. Sélectionner une ligne du journal affiche son enveloppe et son contenu. Le bouton « Arrêter » annule l'exécution ; le tueur illustre l'arrêt par messages `kill` à la fin normale du scénario.

### Scénarios en console

```sh
./run.sh -scenario bad-json
./run.sh -scenario unknown-target
./run.sh -interval 200ms -duration 2s
```

Pour parcourir les dix villes sans répétition avant l'arrêt :

```sh
./run.sh -interval 1s -duration 11s
```

Les durées doivent être positives. Les seuls scénarios acceptés sont `normal`, `bad-json` et `unknown-target`.

## Structure demandée

| Fichier | Responsabilité |
| --- | --- |
| `processus.go` | Type `Message`, `premier_proc`, `second_proc`, `troisieme_proc`, tables des pairs et des messages en attente |
| `queue.go` | Enregistrement, annonces `new`, tampons FIFO, routage, corrélation des confirmations |
| `main.go` | Création de la queue et lancement des trois processus |
| `data/villes.json` | Les dix objets JSON de l'annexe |
| `web.go`, `web/` | Serveur et interface bonus |
| `*_test.go` | Tests du protocole, des processus et de l'API |

## Le protocole

Chaque processus obtient **deux channels** : `in` (queue → processus) et `out` (processus → queue). Le processus ferme son `out` en quittant ; seule la queue ferme les `in`.

```mermaid
sequenceDiagram
    participant E as premier_proc
    participant Q as Queue
    participant P as parser
    E->>Q: put, identifiant, destinataire, JSON
    Q->>P: même message et identifiant
    P->>Q: ok ou error, même identifiant, destinataire vide
    Q->>E: confirmation corrélée
```

1. `AddProcess` refuse un identifiant vide ou déjà enregistré. Les anciens processus reçoivent l'identifiant du nouveau avec `new` ; le nouveau reçoit une annonce pour chaque ancien.
2. L'émetteur attend l'annonce de `parser`, puis mémorise chaque message dans sa map `pending` avant l'envoi.
3. La queue vérifie le destinataire et conserve la relation identifiant → émetteur/destinataire. Un destinataire absent produit `error` sans créer de corrélation.
4. Le parseur tente `json.Unmarshal` dans une `map[string]any`, affiche l'objet et répond `ok` ; un JSON invalide, un tableau ou `null` produit `error` avec le détail.
5. La queue accepte la confirmation uniquement du destinataire attendu, la transmet à l'émetteur puis supprime la corrélation. L'émetteur affiche le retour et retire sa sauvegarde.
6. Le tueur maintient sa table des processus, envoie `kill` à tous les pairs connus et à lui-même, puis se termine sur réception de son propre `kill`.

Les identifiants de message doivent être uniques parmi les messages en attente ; l'émetteur utilise le préfixe `premier_proc-`. Le statut supplémentaire `gone` annonce les départs afin de garder les tables des pairs à jour. Le départ d'un destinataire renvoie une erreur aux émetteurs encore connectés qui attendaient sa réponse.

### Concurrence et limites

`Queue.Run` possède seul les maps de processus, corrélations et tampons. Il utilise `reflect.Select` pour écouter un nombre dynamique de channels et livrer les premiers messages des FIFO quand leur destinataire est prêt. Un destinataire lent ne bloque donc pas les autres échanges. Les maps des processus sont privées à leur goroutine. La collecte web est protégée par un mutex.

Les files sont en mémoire et ne sont pas bornées : elles illustrent le tampon du sujet, sans persistance, limite de capacité, reprise ou garantie de livraison après un arrêt. Un `kill` peut interrompre des messages encore en attente. Il n'y a **aucun timeout de message et aucun réessai**. Les contextes servent seulement à annuler l'application. Les délais utilisés dans les tests détectent les blocages des tests ; ils ne font pas partie du protocole.

L'interface est un outil local de TP, lié par défaut à `127.0.0.1`. Elle autorise une seule démonstration à la fois et garde uniquement l'historique de la dernière exécution.

## Vérification

```sh
./run.sh --test
```

Cette commande exécute `go test -race -cover ./...`, `go vet ./...` et une compilation. Les tests couvrent les inscriptions, les annonces réciproques, les identifiants en doublon, les erreurs de destination, les confirmations `ok`/`error`, le rejet d'une fausse confirmation, l'ordre FIFO avec un destinataire lent, le départ d'un destinataire, le parsing, les trois scénarios, les messages `kill`, l'annulation et le cycle de vie HTTP.

## Comprendre et présenter le TP

Lire [le guide d'explication](docs/explication.md) pour préparer une démonstration et comprendre les choix du code. Les [choix d'interface](docs/design.md) sont documentés séparément. Les trois variantes exploratoires sont conservées sur la branche [`prototype/interface`](https://github.com/NicolasBellina/tp-final-go-message-queue/tree/prototype/interface), hors de `main`.
