# Intention de l'interface bonus

Public : étudiant ou enseignant qui veut suivre un échange par channels.
But : rendre visible la différence entre envoi, traitement et confirmation.

Palette : papier blanc #FFFFFF, bleu ardoise #233F58, bleu canal #176B98,
cyan pâle #E9F5FB, vert réception #247052, rouge erreur #AF3249.
Typographie : Avenir Next (titres et interface), Georgia (grand titre).
Alignement à gauche ; largeur de lecture limitée ; pas de décoration animée.

Trois structures étudiées dans le prototype isolé :

A. Le trajet : processus côte à côte, journal et détail sous le trajet.
[ émetteur ] ---- [ queue ] ---- [ parser ]
[ journal des échanges          ][ JSON ]

B. Le registre : liste dense des messages en premier, processus dans la marge.
[ processus ][ identifiant | destination | état ]

C. L'inspecteur : un échange à la fois, son objet et sa confirmation.
[ message sélectionné ][ objet JSON ]
[ historique horizontal              ]

Autocritique : une grille de statistiques aurait masqué le protocole.
Le choix A privilégie le trajet réel, puis permet de sélectionner un objet.
Les compteurs restent secondaires. Aucun état de succès n'est simulé :
les événements sont produits par la Queue Go et les processus réels.
Le prototype conserve les trois variantes sur une branche dédiée.
