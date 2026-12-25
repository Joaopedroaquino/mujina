# How Mujina looks and sounds

A community project gets its shape from many hands. This page keeps them pointed the same way.

## The logo

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/logo-dark.svg">
  <img alt="A badger in a kimono, with no eyes, next to the name" src="assets/logo-light.svg" width="380">
</picture>

A _mujina_ is a Japanese badger. In a story from 1904, a man meets somebody who cries by the road, well dressed. They turn round, and there is no face. He runs to a man who sells soba, and tells him. "Was it anything like this?", asks the man, and his face becomes like an egg.

The logo is the badger when it is halfway there. It is already in a kimono. Where a badger is dark, it has eyes. Here there is only the dark. The two dots of the _j_ and the _i_ are the only eyes in the picture, and they are in the name.

<img src="assets/icon.svg" width="96" alt="The icon: the head of a badger, with two dark stripes and a red nose">

Below 100 pixels, use the icon.

In the terminal, Mujina is five lines, and gets out of the way:

```
   ██▄▄   ▄▄██
   ▄█▀▀███▀▀█▄
   ▀█▄ ▀█▀ ▄█▀   mujina 0.1.0
     █▄ █ ▄█     Looks like your users. Has no face.
       ▀█▀
```

**One red thing per picture.** It is the nose. In a report, it is the column that somebody has to decide about.

| File                                | Use                                                   |
| ----------------------------------- | ----------------------------------------------------- |
| `logo-light.svg`, `logo-dark.svg`   | READMEs and sites. Transparent background             |
| `icon.svg`, `icon.png`              | Avatars and favicons                                  |
| `social.svg`, `social.png`          | The card that appears when someone shares a link      |
| `demo-light.svg`, `demo-dark.svg`   | The top of the README. It moves by itself             |
| `report-light.svg`, `report-dark.svg` | The report in the README                            |

They live in [`docs/assets`](assets). Don't stretch the badger, change its colours or give it eyes.

## Colours

| Colour    | Hex       | Use                      |
| --------- | --------- | ------------------------ |
| Vermilion | `#E8452C` | The nose, and little else |
| Ink       | `#0A0A0B` | The background of images |

In the terminal, Mujina keeps the colours that people already chose. No colour comes without words, because not everyone sees it. With `NO_COLOR` set, there is none.

## Images

What the commands say in the pictures is real. It comes from [`examples/shop.sql`](../examples/shop.sql). Never edit images by hand:

```bash
make images
```

The two `.png` files are exports of the `.svg` files with the same name. Export them again if the badger changes.

## The voice

Say it once. Say it short. Stop.

- **One idea per sentence.** If a word can go, let it go.
- **Say what is true, not what is flattering.** The copy is hard to read back. It is not anonymous, and we say so before anybody asks.
- **Say what is still readable.** What was hidden makes people feel safe. What was not is what they have to check.
- **Never blame.** Nobody forgot a column. It is a dull column.
- **When something fails, say what happened to each database.** That is the first thing they want to know.
- **Clear beats clever.** The badger can open a page. It can't replace an instruction or an error message.
- **No hype.** No "military-grade", no "100% anonymous", no exclamation marks. Numbers come with how they were measured.

| Instead of                         | Write                                                      |
| ---------------------------------- | ---------------------------------------------------------- |
| Oops! Something went wrong         | There is no copy. shop on localhost was only read.         |
| PII detected (confidence 0.87)     | hidden: the name says "email"                              |
| Your data is now fully anonymized  | It is hard to say who is who in the copy. It is not impossible |
| ERROR: unsupported type geometry   | Somebody has to decide about places.area                   |
| Masking completed successfully     | shop on localhost has the copy: 4,255 rows in 4 tables     |
