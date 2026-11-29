# NSMB DS Remastered — Builder Windows portable

Le ZIP de release contient l’application graphique Windows et tous les éléments nécessaires à la compilation locale.

## Démarrage

1. Extrais **tout le ZIP** dans un dossier local où tu peux écrire. Garde le dossier `Support` à côté de `NSMB-DS-Remastered.exe`.
2. Lance `NSMB-DS-Remastered.exe`.
3. Sélectionne ta ROM USA A2DE révision 0 ou glisse le fichier `.nds` dans la fenêtre.
4. Clique sur **Build**. La fenêtre affiche la sortie de compilation, le temps écoulé et les erreurs.
5. Quand la compilation est terminée, clique sur **Play**. Aux lancements suivants, Play sera directement disponible.

Le package contient les sources et sous-modules, le compilateur MSYS2 UCRT64 (GCC, CMake, Ninja, SDL3) et Python avec ndspy. Il n’est donc pas nécessaire d’installer séparément MSYS2 ou Python. Une fois le ZIP extrait intégralement, la compilation locale ne nécessite pas de connexion Internet.

## Journal et progression de compilation

Pendant un build, la fenêtre affiche les phases, les lignes de CMake/Ninja et une progression par étape. Le journal complet est aussi conservé dans `NSMB-DS-Remastered-build.log` à côté de l'EXE.

## Contenu du package

- `NSMB-DS-Remastered.exe` : interface graphique Build/Play
- `Support/source/` : sources complètes et sous-modules initialisés
- `Support/msys64/ucrt64/` : compilateur Windows, SDL3, CMake et Ninja
- `Support/python/` : environnement Python avec ndspy
- `game_data/` : créé localement après une compilation réussie ; contient la copie locale de la ROM et les exécutables natifs

Ne sépare pas l’EXE du dossier Support. Extrais le package sur un disque local accessible en écriture ; ne lance pas l’EXE depuis le ZIP ou un dossier réseau/en lecture seule.

## ROM acceptée

- USA A2DE, révision 0
- 33 554 432 octets
- SHA-1 : `a22713711b5cd58dfbafc9688dadea66c59888ce`
- SHA-256 : `9f67fef1b4c73e966767f6153431ada3751dc1b0da2c70f386c14a5e3017f354`

La ROM n’est pas incluse dans le ZIP. Le builder la vérifie avant la compilation et la copie dans le dossier local `game_data/`. Ne partage jamais la ROM ni le dossier de jeu généré.

## Limites actuelles

La recompilation reste expérimentale. Le remplacement des modèles/personnages par ceux de New Super Mario Bros. Wii n’est pas encore implémenté. L’option 8x concerne le rendu 3D et doit encore être validée en jeu. La CI vérifie l’interface du builder et la compilation générique du runner, pas l’intégralité de la campagne.
