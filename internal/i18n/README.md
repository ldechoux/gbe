# Traductions de l'interface

Ce dossier contient les libellés affichés par l'émulateur, une langue par fichier JSON dans
`locales/`. Les fichiers sont intégrés au binaire (`go:embed`) : aucune installation n'est
nécessaire, mais toute modification demande de recompiler.

## Ajouter une langue

1. Copier `locales/en.json` en `locales/<code>.json`, où `<code>` est le code ISO 639-1 de la
   langue en minuscules (`es`, `de`, `it`…). Le nom du fichier est la valeur enregistrée dans
   la clé `language` de la config.
2. Renseigner `name` avec le nom de la langue **dans cette langue** (`Espanol`, `Deutsch`) :
   c'est ce qu'affiche l'entrée « Language » du menu.
3. Traduire chaque valeur de `messages` sans toucher aux clés.
4. Lancer `go test ./internal/i18n`, puis recompiler. La langue apparaît automatiquement dans
   le menu, qui fait défiler les langues dans l'ordre alphabétique des codes.

Aucun code Go n'est à modifier.

### Format d'un fichier

```json
{
  "name": "Francais",
  "messages": {
    "menu.resume": "Reprendre",
    "menu.scale": "Echelle   < x%d >"
  }
}
```

### Règles

- **ASCII uniquement.** La police bitmap du menu n'a pas d'accents : écrire `Echelle`, pas
  `Échelle`. Un caractère hors ASCII serait dessiné avec une autre police.
- **Paramètres.** Certains messages contiennent des paramètres au format Go `fmt` (`%s`
  texte, `%d` entier, `%%` signe pourcent). La traduction doit garder les mêmes paramètres,
  dans le même ordre.
- **Alignement.** Les entrées du menu Pause de la forme `Libelle   < %s >` sont alignées
  en colonne : compléter avec des espaces pour que le `<` tombe en 11e position, comme en
  anglais. Les noms de boutons, les actions (`action.*`) et `controls.screenshot` sont
  affichés sur une colonne de 8 caractères : au-delà, l'alignement de la page Contrôles se
  décale.
- **Longueur.** Le panneau du menu s'élargit pour le libellé le plus long ; rester concis.
- **Messages manquants.** Un message absent d'une langue s'affiche en anglais, mais les tests
  exigent que chaque langue définisse exactement les mêmes clés que `en.json`.

### Ce que vérifie `go test ./internal/i18n`

- chaque fichier est un JSON valide avec un `name` ;
- chaque langue a exactement les clés de `en.json` (ni manquante, ni inconnue) ;
- chaque message a les mêmes paramètres `%` que sa version anglaise ;
- tous les textes sont en ASCII ;
- toutes les clés sont documentées dans ce fichier.

## Ajouter un libellé (pour les développeurs)

1. Ajouter la clé dans **tous** les fichiers de `locales/`, en commençant par `en.json`.
2. L'utiliser dans le code avec `g.tr().T("ma.cle")`, ou `l.T("ma.cle", args...)` quand une
   `*i18n.Locale` est déjà disponible.
3. La documenter dans le tableau ci-dessous.

Les clés sont préfixées par la zone de l'interface où elles apparaissent.

## Liste des clés

### `menu.*` — menu Pause (Échap, ou Start+Select à la manette)

| Clé | Paramètres | Usage |
|---|---|---|
| `menu.title` | | Titre du menu Pause |
| `menu.resume` | | Entrée qui ferme le menu et reprend le jeu |
| `menu.palette` | `%s` nom de la palette | Entrée de la page Affichage : choix de la palette (pour un jeu DMG colorisé : `colors.auto` ou une combinaison de boutons, comme `Gauche+B`) |
| `menu.colors` | `%s` `colors.corrected` ou `colors.raw` | Page Affichage : remplace `menu.palette` en mode Game Boy Color : active la correction des couleurs |
| `colors.corrected` | | Couleurs ajustées pour ressembler à l'écran de la Game Boy Color |
| `colors.raw` | | Couleurs telles que le jeu les définit, sans correction |
| `colors.auto` | | Palette qu'une Game Boy Color choisit d'après le titre d'un jeu DMG |
| `menu.colorize` | `%s` `setting.on` ou `setting.off` | Entrée de la page Affichage qui active la colorisation des jeux DMG (appliquée par Réinitialiser), absente pour les jeux Game Boy Color et avec `-model` |
| `setting.on` | | Réglage activé |
| `setting.off` | | Réglage désactivé |
| `menu.games` | | Entrée qui ouvre la page Jeux (grisée sans jeu récent ni jeu dans le dossier des jeux) |
| `menu.display` | | Entrée qui ouvre la page Affichage |
| `menu.controls` | | Entrée qui ouvre la page Contrôles |
| `menu.sound` | | Entrée qui ouvre la page Son |
| `menu.folders` | | Entrée qui ouvre la page Dossiers : dossier des jeux et dossier des boot ROM |
| `menu.link` | | Entrée qui ouvre la page Câble link : héberger, rejoindre, débrancher |
| `menu.camera` | | Entrée qui ouvre la page Caméra, visible seulement pendant une partie de Game Boy Camera |
| `menu.volume` | `%d` volume en pourcent | Entrée de la page Son : réglage du volume (`%%` affiche `%`) |
| `menu.stereo` | `%s` mode de sortie (`stereo.*`) | Entrée de la page Son : comment la stéréo arrive aux oreilles (grisée sur `stereo.mono` avec le filtre `audio_filter.speaker`, qui est mono) |
| `stereo.stereo` | | Sortie : les deux côtés comme la console les mixe |
| `stereo.headphones` | | Sortie pour le casque : chaque oreille entend un peu l'autre côté (crossfeed) |
| `stereo.mono` | | Sortie : les deux côtés mélangés |
| `menu.audio_filter` | `%s` filtre audio (`audio_filter.*`) | Entrée de la page Son : filtre de tonalité |
| `audio_filter.off` | | Aucun filtre audio |
| `audio_filter.soft` | | Filtre qui adoucit un peu les aigus |
| `audio_filter.warm` | | Filtre qui adoucit nettement les aigus |
| `audio_filter.speaker` | | Filtre qui imite le haut-parleur de la console : mono, sans graves ni aigus |
| `menu.menu_sounds` | `%s` `setting.on` ou `setting.off` | Entrée de la page Son : les sons joués quand on se sert des menus |
| `menu.scale` | `%d` facteur d'échelle | Entrée de la page Affichage : taille de la fenêtre |
| `menu.monitor` | `%d` numéro de l'écran (à partir de 1), `%s` son nom | Entrée de la page Affichage, visible avec au moins deux écrans : l'écran où s'ouvre la fenêtre, par exemple une TV en AirPlay |
| `menu.fullscreen` | `%s` `fullscreen.on` ou `fullscreen.off` | Entrée de la page Affichage : passe du plein écran à la fenêtre, comme F11, y compris à la manette |
| `fullscreen.on` | | Mode d'affichage : plein écran |
| `fullscreen.off` | | Mode d'affichage : fenêtre |
| `menu.filter` | `%s` nom du filtre (`filter.*`) | Entrée de la page Affichage : choix du filtre |
| `filter.nearest` | | Filtre par défaut : pixels carrés, agrandis d'un facteur entier |
| `filter.sharp` | | Filtre qui remplit l'écran avec des pixels nets, bords adoucis sur un pixel de l'écran |
| `filter.lcd` | | Filtre qui imite la grille de l'écran d'origine |
| `filter.scale2x` | | Filtre Scale2x (nom de l'algorithme) |
| `filter.scale3x` | | Filtre Scale3x (nom de l'algorithme) |
| `filter.mmpx` | | Filtre MMPX (nom de l'algorithme) |
| `menu.ghosting` | `%s` `setting.off`, `ghosting.simple` ou `ghosting.accurate` | Entrée de la page Affichage qui règle la rémanence : chaque image se mélange à la précédente, comme sur l'écran LCD |
| `ghosting.simple` | | Rémanence simple : l'image et la précédente à parts égales |
| `ghosting.accurate` | | Rémanence fidèle à l'écran LCD : poids alternés d'une ligne à l'autre (comme SameBoy) |
| `menu.fast_forward` | `%d` vitesse (2 à 8) | Entrée de réglage de la vitesse de l'avance rapide |
| `menu.language` | `%s` valeur `name` de la langue | Entrée de choix de la langue |
| `menu.save_state` | | Entrée qui sauvegarde l'état de la partie |
| `menu.load_state` | | Entrée qui recharge l'état sauvegardé |
| `menu.reset` | | Entrée qui réinitialise la console |
| `menu.quit` | | Entrée qui quitte l'émulateur |
| `menu.footer` | | Aide en bas du menu (raccourcis clavier) |
| `menu.footer_pad` | | Aide en bas du menu quand une manette est branchée |
| `menu.footer_color` | | `menu.footer` en mode Game Boy Color, où P règle la correction des couleurs |
| `menu.footer_pending` | | Remplace l'aide en bas du menu tant que le mode de la console (colorisé ou non) diffère du réglage : Réinitialiser l'applique |
| `menu.footer_color_pad` | | `menu.footer_pad` en mode Game Boy Color |

### `display.*` — page Affichage

Ses entrées réutilisent les libellés `menu.palette` (ou `menu.colors`), `menu.colorize`,
`menu.scale`, `menu.monitor`, `menu.fullscreen`, `menu.filter` et `menu.ghosting`, et l'aide en bas du menu Pause.

| Clé | Paramètres | Usage |
|---|---|---|
| `display.title` | | Titre de la page |
| `display.back` | | Entrée qui revient au menu Pause |

### `sound.*` — page Son

Ses entrées utilisent les libellés `menu.volume`, `menu.stereo`, `menu.audio_filter` et `menu.menu_sounds`. En bas de la page, l'aide
explique la sortie ou le filtre sélectionnés, et sinon reprend celle du menu Pause.

| Clé | Paramètres | Usage |
|---|---|---|
| `sound.title` | | Titre de la page |
| `sound.back` | | Entrée qui revient au menu Pause |
| `sound.help_stereo` | | Aide en bas de la page : la sortie `stereo.stereo` |
| `sound.help_headphones` | | Aide en bas de la page : la sortie `stereo.headphones` |
| `sound.help_mono` | | Aide en bas de la page : la sortie `stereo.mono` |
| `sound.help_off` | | Aide en bas de la page : le filtre `audio_filter.off` |
| `sound.help_soft` | | Aide en bas de la page : le filtre `audio_filter.soft` |
| `sound.help_warm` | | Aide en bas de la page : le filtre `audio_filter.warm` |
| `sound.help_speaker` | | Aide en bas de la page : le filtre `audio_filter.speaker` |
| `sound.help_menu_sounds` | | Aide en bas de la page : l'entrée `menu.menu_sounds` |


### `folders.*` — page Dossiers (menu Pause)

Trois onglets : le dossier des jeux (`games_dir.*`), celui des boot ROM (`boot_rom.*`) et ceux
des captures (`captures.*`).

| Clé | Paramètres | Usage |
|---|---|---|
| `folders.title` | | Titre de la page |
| `folders.games` | | Onglet du dossier des jeux |
| `folders.boot_rom` | | Onglet du dossier des boot ROM |
| `folders.captures` | | Onglet des dossiers des captures |

### `captures.*` — page Dossiers, onglet des captures

Les dossiers où gbe enregistre les captures d'écran (« photos ») et les vidéos.

| Clé | Paramètres | Usage |
|---|---|---|
| `captures.screenshots` | | Entrée qui ouvre le choix du dossier des captures d'écran |
| `captures.videos` | | Entrée qui ouvre le choix du dossier des vidéos |
| `captures.defaults` | | Entrée qui revient aux dossiers par défaut |
| `captures.screenshots_folder` | `%s` dossier | Bas de l'onglet : où vont les captures d'écran |
| `captures.videos_folder` | `%s` dossier | Bas de l'onglet : où vont les vidéos |
| `captures.screenshots_title` | | Titre du sélecteur de dossier du système |
| `captures.videos_title` | | Même chose pour les vidéos |

### `games_dir.*` — page Dossiers, onglet des jeux

Le dossier où gbe liste les jeux (ses sous-dossiers compris), pour la page Jeux.

| Clé | Paramètres | Usage |
|---|---|---|
| `games_dir.choose` | | Entrée qui ouvre le dialogue du système pour choisir le dossier |
| `games_dir.count` | `%d` nombre de jeux | Ligne d'information : les jeux trouvés dans le dossier |
| `games_dir.none` | | Ligne d'information : aucun dossier choisi |
| `games_dir.scanning` | | Ligne d'information : le dossier est en cours de lecture |
| `games_dir.forget` | | Entrée qui oublie le dossier choisi (grisée sans dossier) |
| `games_dir.folder_none` | | Pied de page : aucun dossier choisi (sinon `boot_rom.folder`) |
| `games_dir.dialog_title` | | Titre du dialogue du système (police du système : accents permis) |
| `games_dir.empty` | | Notification : le dossier choisi n'a aucun jeu |

### `camera.*` — page Caméra (menu Pause, cartouche Game Boy Camera)

Ce que voit le capteur de la Game Boy Camera : une webcam, une image choisie par le joueur, ou du bruit.

| Clé | Paramètres | Usage |
|---|---|---|
| `camera.title` | | Titre de la page |
| `camera.source` | `%s` `camera.source_image` ou `camera.source_webcam` | Entrée qui choisit ce que voit la caméra (absente sur les systèmes sans webcam) |
| `camera.source_image` | | Valeur de `camera.source` : l'image choisie |
| `camera.source_webcam` | | Valeur de `camera.source` : une webcam |
| `camera.device` | `%s` nom de la webcam (défile s'il est long), ou `camera.device_default` | Entrée qui choisit la webcam (grisée quand la caméra voit l'image) |
| `camera.device_default` | | Valeur de `camera.device` : la webcam par défaut du système |
| `camera.choose` | | Entrée qui ouvre la fenêtre de choix d'une image : ce que voit la caméra |
| `camera.forget` | | Entrée qui oublie l'image : la caméra voit du bruit (grisée sans image) |
| `camera.mirror` | `%s` `setting.on` ou `setting.off` | Entrée qui retourne l'image de gauche à droite, comme dans un miroir |
| `camera.back` | | Entrée qui revient au menu Pause |
| `camera.image` | `%s` nom du fichier de l'image | Pied de page : l'image que voit la caméra (défile si elle est longue) |
| `camera.image_none` | | Pied de page, sans image |
| `camera.webcam_on` | | Pied de page : la webcam marche |
| `camera.webcam_opening` | | Pied de page : la webcam s'ouvre (le système peut demander l'autorisation) |
| `camera.webcam_off` | | Pied de page : la webcam n'a pas pu s'ouvrir |
| `camera.experimental` | | Pied de page, sous l'état de la webcam, sous Linux et Windows : la webcam y est encore expérimentale |
| `camera.help` | | Pied de page, deuxième ligne : on peut aussi déposer une image sur la fenêtre |
| `camera.dialog_title` | | Titre de la fenêtre de choix d'une image, ouverte par le système (accents permis) |
| `camera.loaded` | `%s` nom du fichier | Notification : la caméra voit maintenant cette image |
| `camera.unreadable` | `%s` nom du fichier | Notification : l'image choisie ou déposée ne peut pas être lue |
| `camera.denied` | | Notification : le système refuse l'accès à la caméra (à autoriser dans ses réglages) |
| `camera.no_webcam` | | Notification : aucune webcam, ou la webcam choisie est débranchée |
| `camera.webcam_failed` | | Notification : la webcam ne s'ouvre pas pour une autre raison |

### `link.*` — page Câble link (menu Pause)

Relier deux gbe du réseau local : héberger une partie, en rejoindre une trouvée sur le réseau ou à une adresse saisie, débrancher.

| Clé | Paramètres | Usage |
|---|---|---|
| `link.title` | | Titre de la page Câble link |
| `link.host` | | Entrée : attendre qu'un autre gbe se connecte, en s'annonçant sur le réseau local |
| `link.join` | | Entrée qui ouvre la liste des gbe qui hébergent sur le réseau local |
| `link.cancel` | | Entrée : arrêter d'héberger ou de se connecter |
| `link.unplug` | | Entrée : couper la connexion en cours |
| `link.back` | | Entrée qui revient à la page précédente |
| `link.help` | | Pied de page : à quoi sert le câble link |
| `link.waiting` | | Pied de page : on héberge, en attendant l'autre gbe |
| `link.address` | | Pied de page : l'adresse de cette machine, `%s` adresse IP (et port s'il n'est pas 5555) |
| `link.joining` | | Pied de page : connexion en cours, `%s` nom ou adresse de l'autre gbe |
| `link.connected` | | Pied de page : câble branché, `%s` nom de l'autre machine |
| `link.connected_help` | | Pied de page : ce qui est refusé pendant une liaison |
| `link.host_failed` | | Pied de page : l'écoute a échoué, `%s` erreur (port déjà pris…) |
| `link.join_title` | | Titre de la page qui liste les gbe qui hébergent |
| `link.searching` | | Pied de page de la liste, pendant la recherche |
| `link.none` | | Pied de page : aucun gbe trouvé pour l'instant |
| `link.browse_failed` | | Pied de page : la recherche n'a pas pu démarrer, `%s` erreur |
| `link.no_game` | | Dans la liste, à la place du titre d'un gbe qui héberge sans jeu lancé |
| `link.enter_address` | | Dans la liste, entrée qui ouvre la page où saisir l'adresse d'un gbe que la recherche ne trouve pas |
| `link.address_title` | | Titre de la page de saisie de l'adresse |
| `link.address_help` | | Pied de page de la saisie : Haut/Bas changent le chiffre, OK se connecte |
| `link.bad_address` | | Pied de page : un nombre de l'adresse dépasse 255 |

### `boot_rom.*` — page Dossiers, onglet des boot ROM

Le dossier des boot ROM choisi par le joueur, et si elles sont trouvées. `boot_rom.folder` et
`boot_rom.back` servent aussi à l'onglet des jeux.

| Clé | Paramètres | Usage |
|---|---|---|
| `boot_rom.title` | | Titre de la page |
| `boot_rom.choose` | | Entrée qui ouvre le dialogue du système pour choisir le dossier |
| `boot_rom.auto` | | Entrée qui oublie le dossier choisi et revient aux dossiers `bios` par défaut |
| `boot_rom.gb` | `%s` : `boot_rom.found` ou `boot_rom.missing` | Ligne d'information : la boot ROM Game Boy |
| `boot_rom.gbc` | `%s` : `boot_rom.found` ou `boot_rom.missing` | Ligne d'information : la boot ROM Game Boy Color |
| `boot_rom.found` | | La boot ROM est trouvée |
| `boot_rom.missing` | | La boot ROM est absente |
| `boot_rom.back` | | Entrée qui revient au menu Pause |
| `boot_rom.folder` | `%s` : le dossier, raccourci | Pied de page : le dossier choisi |
| `boot_rom.folder_auto` | | Pied de page : aucun dossier choisi |
| `boot_rom.dialog_title` | | Titre du dialogue du système (police du système : accents permis) |
| `boot_rom.picker_failed` | | Notification : le dialogue n'a pas pu s'ouvrir (Linux sans `zenity`) |
| `boot_rom.empty` | | Notification : le dossier choisi n'a aucune boot ROM |
### `start.*` — écran de reprise (au lancement, si une sauvegarde d'état existe)

| Clé | Paramètres | Usage |
|---|---|---|
| `start.title` | | Titre de l'écran |
| `start.resume` | | Entrée qui recharge la partie sauvegardée |
| `start.fresh` | | Entrée qui démarre une nouvelle partie |
| `start.footer` | | Aide en bas de l'écran, quand la date de sauvegarde est inconnue |
| `start.saved_at` | `%s` date formatée | Bas de l'écran : date de la sauvegarde |
| `start.other_mode_dmg` | | Ligne ajoutée sous la date quand la partie a été sauvegardée en DMG alors que le réglage demande la colorisation |
| `start.other_mode_color` | | Même chose pour une partie colorisée quand la colorisation est désactivée |
| `start.date_format` | | Format de cette date, au format Go `time` (voir ci-dessous) |

`start.date_format` n'est pas un texte libre mais un modèle de date Go : `02` jour,
`01` mois, `2006` année, `15` heure, `04` minutes. Exemple : `02/01/2006 a 15:04` donne
`27/09/2026 a 11:30`. Le reste du texte (`a`, `at`) est recopié tel quel, à condition de ne
contenir aucun de ces nombres ni de mots comme `Jan` ou `Mon`, que Go interpréterait.

### `drop.*` — écran d'accueil (lancé sans ROM)

| Clé | Paramètres | Usage |
|---|---|---|
| `drop.title` | | Invite à déposer une ROM sur la fenêtre |
| `drop.formats` | | Formats acceptés, sous l'invite |
| `drop.hint` | | Aide en bas de l'écran : comment ouvrir le menu |
| `drop.recent` | | Titre de la liste des derniers jeux lancés, sous l'invite |
| `drop.hint_recent` | | Aide en bas de l'écran quand la liste des derniers jeux est affichée : comment lancer un jeu et ouvrir le menu |
| `drop.all_games` | | Entrée sous les derniers jeux, qui ouvre la liste de tous les jeux du dossier des jeux (grisée sans jeu dans le dossier) |
| `drop.all_games_count` | `%d` nombre de jeux | La même, quand le dossier a des jeux |

### `switch.*` — page Nouveau jeu (une ROM déposée pendant une partie)

| Clé | Paramètres | Usage |
|---|---|---|
| `switch.title` | | Titre de la page |
| `switch.launch` | `%s` titre du jeu déposé | Entrée qui lance le jeu déposé |
| `switch.keep` | | Entrée qui garde la partie en cours |
| `switch.footer` | | Bas de la page : la partie en cours sera sauvegardée avant de changer de jeu |

### `games.*` — page Jeux (menu Pause)

Deux onglets : les derniers jeux lancés, et tous ceux du dossier des jeux. Les jeux y sont
nommés par leur nom de fichier, qui n'est pas traduit.

| Clé | Paramètres | Usage |
|---|---|---|
| `games.title` | | Titre de la page |
| `games.recent` | | Onglet des derniers jeux lancés |
| `games.all` | | Onglet de tous les jeux du dossier (grisé sans jeu) |
| `games.all_count` | `%d` nombre de jeux | Le même, quand le dossier a des jeux |
| `games.empty` | | Seule ligne de l'onglet de tous les jeux quand le dossier n'en a aucun |
| `games.position` | `%d` rang du jeu sélectionné, `%d` nombre de jeux | Bas de la page : la place du jeu dans la liste |
| `games.saved_at` | `%s` date au format `start.date_format` | Bas de la page : quand le jeu sélectionné a été sauvegardé (save state) |

### `recent.*` — page Jeux, onglet des derniers jeux

| Clé | Paramètres | Usage |
|---|---|---|
| `recent.current` | `%s` nom du jeu | Le jeu de la liste qui est en cours (aussi dans l'onglet de tous les jeux) |
| `recent.back` | | Entrée qui revient au menu Pause |
| `recent.footer` | | Bas de la page : la partie en cours sera sauvegardée avant de changer de jeu |

### `error.*` — fichier déposé qui ne peut pas être lancé (notification)

| Clé | Paramètres | Usage |
|---|---|---|
| `error.not_rom_ext` | `%s` nom du fichier | L'extension n'est ni `.gb`, ni `.gbc`, ni `.zip` |
| `error.folder` | | Un dossier a été déposé |
| `error.zip_empty` | | L'archive zip ne contient aucune ROM |
| `error.not_gb` | | Le fichier est trop petit ou trop gros pour une ROM |
| `error.unsupported_cart` | `%s` type de cartouche, en hexadécimal (`0x22`) | La cartouche utilise un contrôleur (MBC) non émulé |
| `error.recent_missing` | `%s` titre du jeu | Le jeu choisi dans la liste des derniers jeux n'existe plus : il est retiré de la liste |
| `error.unreadable` | `%s` nom du fichier | Le fichier ne peut pas être lu (ou la boot ROM est invalide) |

### `controls.*` — page Contrôles

| Clé | Paramètres | Usage |
|---|---|---|
| `controls.title` | | Titre de la page |
| `controls.keyboard` | | Onglet Clavier |
| `controls.gamepad` | | Onglet Manette |
| `controls.screenshot` | | Ligne du raccourci de capture d'écran (8 caractères max) |
| `controls.record` | | Ligne du raccourci (ou du bouton) qui démarre et arrête une vidéo (8 caractères max) |
| `controls.press_key` | | Remplace la touche pendant qu'on attend la nouvelle touche |
| `controls.press_button` | | Remplace le bouton pendant qu'on attend le nouveau bouton de manette |
| `controls.press_combo` | | Remplace le raccourci pendant qu'on attend la nouvelle combinaison |
| `controls.defaults` | | Entrée qui rétablit les réglages par défaut de l'onglet |
| `controls.back` | | Entrée qui revient au menu Pause |
| `controls.footer` | | Aide en bas de l'onglet Clavier |
| `controls.cancel` | | Aide en bas de la page pendant une attente de touche ou de bouton |
| `controls.pad_name` | `%s` nom de la manette | Bas de l'onglet Manette |
| `controls.pad_disconnected` | | Message quand la manette est débranchée sur l'onglet Manette |
| `controls.vibration` | | Entrée de l'onglet Manette des vibrations, suivie de `controls.unavailable` quand la manette ne peut pas vibrer |
| `controls.vibration_mode` | `%s` `vibration.off`, `vibration.cartridge` ou `vibration.all` | Entrée de l'onglet Manette qui choisit quand la manette vibre |
| `vibration.off` | | Vibrations coupées |
| `vibration.cartridge` | | Vibrations des seules cartouches à moteur (Pokémon Pinball…) |
| `vibration.all` | | Vibrations aussi dans les autres jeux, devinées d'après les sons de chocs |
| `controls.vibration_strength` | `%s` la place du curseur, dessiné par-dessus | Entrée de l'onglet Manette qui règle l'intensité des vibrations, grisée quand elles sont coupées. Le curseur commence là où le `<` de `controls.vibration_mode` est affiché |
| `controls.vibration_test` | | Entrée de l'onglet Manette qui fait vibrer la manette une demi-seconde |
| `controls.unavailable` | | Suit `controls.vibration` quand la manette ne peut pas vibrer |
| `controls.no_vibration` | | Bas de l'onglet Manette sur les entrées de vibration grisées |
| `controls.key_used_by_button` | `%s` nom de la touche | Refus : la touche choisie pour la capture sert déjà à un bouton |
| `controls.key_used_by_screenshot` | `%s` nom de la touche | Refus : la touche choisie pour un bouton sert déjà à la capture |
| `controls.key_used_by_record` | `%s` nom de la touche | Refus : la touche choisie sert déjà à la vidéo |

### `button.*` — boutons de la Game Boy (page Contrôles, 8 caractères max)

| Clé | Usage |
|---|---|
| `button.up` | Croix directionnelle, haut |
| `button.down` | Croix directionnelle, bas |
| `button.left` | Croix directionnelle, gauche |
| `button.right` | Croix directionnelle, droite |
| `button.a` | Bouton A |
| `button.b` | Bouton B |
| `button.start` | Bouton Start |
| `button.select` | Bouton Select |

### `action.*` — actions de l'émulateur (page Contrôles, 8 caractères max)

| Clé | Usage |
|---|---|
| `action.fast_forward` | Touche à maintenir pour l'avance rapide |
| `action.rewind` | Touche à maintenir pour revenir en arrière |

### `toast.*` — notifications temporaires en bas à gauche de l'écran

| Clé | Paramètres | Usage |
|---|---|---|
| `toast.state_saved` | | L'état de la partie a été sauvegardé |
| `toast.save_failed` | `%s` erreur | La sauvegarde de l'état a échoué |
| `toast.no_state` | | Chargement demandé sans sauvegarde existante |
| `toast.state_unreadable` | `%s` erreur | La sauvegarde existe mais n'a pas pu être chargée |
| `toast.state_restored` | | L'état a été rechargé |
| `toast.link_connected` | | Le câble link vient de se connecter à l'autre gbe |
| `toast.link_disconnected` | | La connexion du câble link s'est coupée |
| `toast.link_blocked` | | Rembobinage, avance rapide ou chargement d'état refusés pendant une liaison |
| `toast.screenshot` | `%s` nom du fichier | Capture d'écran enregistrée |
| `toast.screenshot_failed` | `%s` erreur | La capture d'écran a échoué |
| `toast.video` | `%s` nom du fichier | Vidéo enregistrée |
| `toast.video_failed` | `%s` erreur | L'enregistrement de la vidéo a échoué |
| `toast.game_loaded` | `%s` titre du jeu | Un jeu déposé sur la fenêtre a démarré |
| `toast.same_game` | | Le jeu déposé est celui en cours |
| `toast.other_slot` | `%s` nom du fichier de sauvegarde | Le jeu lancé est déjà ouvert dans un autre gbe : celui-ci sauvegarde dans ses propres fichiers (`jeu.2.sav`…) |
| `toast.restart_failed` | `%s` erreur | Le redémarrage dans le mode choisi a échoué |

### `title.*` — titre de la fenêtre

| Clé | Usage |
|---|---|
| `title.paused` | Remplace le nombre d'images par seconde quand le jeu est en pause |

### `key.*` — noms des touches du clavier

Les touches qui produisent un caractère (lettres, chiffres, ponctuation) affichent ce
caractère selon la disposition du clavier, sans traduction. Ces clés nomment les autres.

| Clé | Paramètres | Usage |
|---|---|---|
| `key.arrow_up` | | Flèche haut |
| `key.arrow_down` | | Flèche bas |
| `key.arrow_left` | | Flèche gauche |
| `key.arrow_right` | | Flèche droite |
| `key.enter` | | Entrée |
| `key.numpad_enter` | | Entrée du pavé numérique |
| `key.space` | | Barre d'espace |
| `key.tab` | | Tabulation |
| `key.backspace` | | Retour arrière |
| `key.escape` | | Échap |
| `key.delete` | | Suppr |
| `key.insert` | | Inser |
| `key.home` | | Début |
| `key.end` | | Fin |
| `key.page_up` | | Page précédente |
| `key.page_down` | | Page suivante |
| `key.caps_lock` | | Verrouillage majuscules |
| `key.shift_left` | | Maj gauche |
| `key.shift_right` | | Maj droite |
| `key.control_left` | | Ctrl gauche |
| `key.control_right` | | Ctrl droite |
| `key.alt_left` | | Alt gauche |
| `key.alt_right` | | Alt droite |
| `key.meta_left` | `%s` `Cmd` (macOS) ou `Meta` | Touche Cmd / Windows gauche |
| `key.meta_right` | `%s` `Cmd` (macOS) ou `Meta` | Touche Cmd / Windows droite |
| `key.numpad` | `%s` touche du pavé (`1`, `Add`…) | Touche du pavé numérique, pour la distinguer de la rangée principale |

### `pad.*` — noms des boutons de manette

Seuls les noms qui varient selon la langue sont traduits ; les sigles imprimés sur les
manettes (`A`, `LB`, `R2`, `Options`, `Home`…) restent tels quels.

| Clé | Usage |
|---|---|
| `pad.view` | Bouton Vue des manettes Xbox |
| `pad.cross` | Bouton Croix des manettes PlayStation |
| `pad.circle` | Bouton Rond des manettes PlayStation |
| `pad.square` | Bouton Carré des manettes PlayStation |
| `pad.triangle` | Bouton Triangle des manettes PlayStation |
| `pad.dpad_up` | Croix directionnelle de la manette, haut |
| `pad.dpad_down` | Croix directionnelle de la manette, bas |
| `pad.dpad_left` | Croix directionnelle de la manette, gauche |
| `pad.dpad_right` | Croix directionnelle de la manette, droite |
| `pad.left_stick` | Clic du stick gauche |
| `pad.right_stick` | Clic du stick droit |
