# WoWSims Forever icon coverage

Audit of WoWSims Forever revision `40c1345bec8195c7db6418c3bfef1a6fa12beafc` and WoW Forever client build `1.60.1.71542`.

| Catalog rows | Total | Real artwork available | Fallbacks |
| --- | ---: | ---: | ---: |
| Database items and consumables | 12,054 | 12,050 | 4 |
| Database spells | 2,663 | 2,663 | 0 |
| Database enchant rows | 268 | 268 | 0 |
| Tooltip-only items | 13,247 | 13,240 | 7 |
| Tooltip-only spells | 30,512 | 30,228 | 284 |
| **Total** | **58,744** | **58,449** | **295** |

Items and spells are counted once per ID across the main and leftover databases. Consumables are included with items. Tooltip-only rows come from the two WoWSims tooltip databases and exclude IDs already counted under the database. Enchants are counted by effect ID, slot type, and name. The tutor uses the item and spell mappings for gear, consumables, combat actions, and auras.

The database's four remaining item fallbacks are `Template Item` (`253884`), `DNT HEAD` (`276719`), `DNT CHEST` (`276721`), and `DNT LEGS` (`276725`). The extended tooltip catalog has 275 entries without an identified icon and 16 mount or companion spells with an icon assignment whose image was unavailable. See [every remaining fallback](icon-fallbacks.csv).

## Reproduce the audit

Run `make setup` to get the pinned database. Use Python 3 with Pillow installed and `curl` on your path.

```sh
./scripts/audit-icons
```

For a fresh check of the remote sources, pass `--cache "$(mktemp -d)"`. The script updates the app's [icon catalog](../internal/forever/icon-catalog.json), bundles client textures where necessary, and regenerates the fallback CSV.

The audit joins WoWSims icon and tooltip records to client file IDs. It resolves item appearance icons when the item's own row has no icon. It checks filenames against the WoWSims hosted manifest and the Wowhead image CDN. For missing images with a known file ID, it decodes the publicly available client texture to a local JPEG. The app serves bundled images first, followed by the WoWSims or Wowhead image host.

The audit uses the [WoWSims database](https://github.com/wowsims/forever/tree/40c1345bec8195c7db6418c3bfef1a6fa12beafc/assets/database), [WoWSims hosted icon manifest](https://www.wowsims.com/forever/assets/icons/manifest.json), [client item appearance table](https://wago.tools/db2/ItemAppearance?build=1.60.1.71542), [client spell icon table](https://wago.tools/db2/SpellMisc?build=1.60.1.71542), and the [Wowhead CDN](https://wow.zamimg.com/images/wow/icons/medium/inv_chest_leather_08.jpg).
