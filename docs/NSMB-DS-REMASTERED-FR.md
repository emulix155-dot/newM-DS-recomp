# NSMB DS Remastered — état du projet

## Objectif

Construire une version Windows native de **New Super Mario Bros. DS** à partir d'une ROM personnelle, en conservant les routines ARM9/ARM7 du jeu et en modernisant progressivement la présentation :

- rendu 3D interne jusqu'à 8× lorsque le pilote OpenGL expose assez de mémoire de buffers ;
- présentation finale sur un seul écran ;
- remplacement ciblé des modèles, textures et animations de Mario et Luigi par les ressources de New Super Mario Bros. Wii ;
- conservation de la logique de jeu DS, des niveaux, de la physique et des collisions.

## Ce qui est actuellement présent dans la branche `remastered`

1. Le projet NSMB DS utilise son pipeline de préparation ROM et de recompilation statique ARM9/ARM7/overlays existant.
2. Le runner natif sait charger les banques générées pour l'identité exacte de la ROM A2DE.
3. Le parseur de configuration et le renderer acceptent désormais une cible de résolution 3D interne jusqu'à 8×, avec contrôle des capacités OpenGL au démarrage.
4. Le mode `top-only` affiche uniquement l'écran supérieur ; les clics sur celui-ci sont redirigés vers l'écran tactile DS virtuel pour les interactions de menu.
5. Le démarrage du renderer vérifie la limite réelle `GL_MAX_SHADER_STORAGE_BLOCK_SIZE` et la taille maximale des textures du GPU avant d'allouer les buffers du mode haute résolution.
6. Le script `tools/build_windows.ps1` orchestre la génération des banques, la compilation du runner, les tests de configuration et la création du launcher Windows.
7. `tools/nsmb-builder` contient un exécutable CLI Go qui reçoit la ROM en argument, vérifie sa signature exacte, puis lance la chaîne PowerShell.

## Pré-requis ROM

Le profil actuel ne prend en charge que la ROM propre **USA A2DE, revision 0** :

- taille : 33 554 432 octets ;
- game code : `A2DE` ;
- SHA-1 : `a22713711b5cd58dfbafc9688dadea66c59888ce` ;
- SHA-256 : `9f67fef1b4c73e966767f6153431ada3751dc1b0da2c70f386c14a5e3017f354`.

Le builder refuse tout autre dump plutôt que de produire un binaire potentiellement incorrect. Les ROM ne sont pas stockées dans GitHub et ne doivent pas être distribuées avec les artefacts.

## Construire sous Windows

Cloner la branche avec ses sous-modules :

```powershell
git clone --recurse-submodules --branch remastered https://github.com/emulix155-dot/newM-DS-recomp.git
cd newM-DS-recomp
```

Installer MSYS2 et ouvrir le terminal **UCRT64** (MINGW64 est déprécié), puis dans ce terminal :

```bash
pacman -S --needed mingw-w64-ucrt-x86_64-gcc mingw-w64-ucrt-x86_64-cmake mingw-w64-ucrt-x86_64-ninja mingw-w64-ucrt-x86_64-sdl3
```

Installer Python 3.11 ou plus récent. Le script installe `ndspy` dans cet environnement s'il manque.

Placer `NSMB-DS-Remastered-Builder.exe` à la racine du dépôt, puis :

```powershell
.\NSMB-DS-Remastered-Builder.exe "D:\Games\New Super Mario Bros. (USA).nds"
```

Options :

```powershell
# Vérifie uniquement l'identité du dump
.\NSMB-DS-Remastered-Builder.exe -verify-only "D:\Games\New Super Mario Bros. (USA).nds"

# Compile sans ouvrir le launcher à la fin
.\NSMB-DS-Remastered-Builder.exe -no-launch "D:\Games\New Super Mario Bros. (USA).nds"
```

Le dossier final est créé dans `dist/NSMB-DS-Remastered`. Il contient une copie locale de la ROM afin que le launcher la détecte automatiquement. Ne pas téléverser ni redistribuer ce dossier.

## Limites actuelles — ne pas confondre cible et fonctionnalité validée

- **8× :** le paramètre 3D et le contrôle de capacité GPU sont implémentés, mais le runner n'a pas encore été compilé/testé sur une carte graphique Windows réelle. Le rendu 2D, les textures et l'interface ne passent pas automatiquement en 8×. Sur un pilote qui n'offre pas les buffers nécessaires, le renderer automatique doit revenir au rendu logiciel.
- **Un seul écran :** le mode `top-only` est maintenant intégré au frontend et sélectionné par défaut dans le launcher. L'écran inférieur n'est pas affiché ; les clics de souris sur l'écran supérieur sont transmis comme coordonnées tactiles à l'écran DS virtuel. Ce parcours doit encore être validé sur un build Windows réel, notamment les menus et mini-jeux tactiles.
- **Modèles Wii :** pas encore intégrés. Le modèle DS et son système d'animation restent en place. Le portage Wii demandera conversion BRRES → représentation native, remappage du squelette et adaptation des animations qui n'ont pas d'équivalent DS.
- **Jouabilité complète :** aucun test de campagne complet n'a encore certifié tous les niveaux, mini-jeux, scènes et transitions sous recompilation statique.

## Prochain jalon technique

Priorité immédiate : obtenir un build Windows local du runner, lancer A2DE et valider le rendu 8× ainsi que le mode `top-only` dans les menus et les séquences tactiles. Ensuite, faire un prototype de remplacement de Mario (modèle + idle/run/jump) avant d'étendre à Luigi et aux autres états.
