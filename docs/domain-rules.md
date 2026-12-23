# Domain rules

This file states the product rules the owner has decided. Code is the source of truth for how the app behaves; this file is the source of truth for how it is meant to behave. Where the two differ, the code is behind and an open issue tracks the gap.

Each rule is a current rule. Change a rule here in the same change that changes the behaviour.

## Learning day

- A learning day is the UTC calendar day. For a learner in Japan it starts at 09:00.
- Every "today" rule uses the learning day: which cards are due today, which cards were already answered today, the streak, and the elapsed days used for scheduling.
- A card answered at the end of one learning day may be served at the start of the next. That counts as one day elapsed.

## Ratings and scheduling

- The learner rates a card Again, Hard or Easy.
- Only the first rating of a card in a learning day counts. A later rating that day is ignored, and the learner is told briefly that it was not counted.
- A card that received a counted rating is not served again until the next learning day.
- Easy is scheduled with the FSRS Good grade. Hard uses the FSRS Hard grade.
- No interval exceeds 180 days. Starting from a new card, consecutive on-time Easy ratings give 3, 14, 57 and 180 days, then 180 days each time.
- Again always schedules the card for the next learning day, whatever its stability was.
- A card is learned when its stability is at least 7 days. A new card reaches that on its second consecutive Easy.
- The downward drag that rates a card Hard commits at about 1 cm of travel (38 CSS px).

## Learn queue

- One fetch serves 20 cards by default, mixing new cards and due reviews at the learner's new-card ratio.
- The new-card ratio only has to hold within one fetch. There is no daily cap on new cards.
- Any signed-in user may change their own new-card ratio through the API. The settings screen shows the control to admins only.
- Of the review slots in a fetch, 20% (rounded down, but at least one when there is a review slot) go to the due cards with the lowest retrievability. The remaining review slots go to the due cards with the highest retrievability first.
- New cards are served newest batch first. Inside a batch they keep their original order.
- A batch is the set of cards created by one import, one merge of an official deck or one sync. A card added by hand is a batch of its own.

## Practice

- Practice covers the cards the learner already rated in the current learning day. It never changes a schedule or a statistic.
- A card rated Again or Hard in practice comes back a few cards later, until it is rated Easy.

## Statistics

- Retention rate is the share of reviews not rated Again, among reviews of learned cards.
- The statistics show no lapse rate.
- The streak counts consecutive learning days with at least one review. When the current learning day has no review yet, the screen shows the streak through the previous day and labels it as such.
- The weak-card list leaves out cards that are learned.
- Deleting a card or a deck keeps the review history. The streak and the review count do not change.

## Card list

- The card list shows the newest batch first. Inside a batch the cards keep their original order.
- A card the learner has just added appears at the top and stays there after a reload.

## Text import

- A line becomes one card. The line is trimmed first. `<ja>` below stands for Japanese text.
- If a tab or a full-width space (U+3000) comes before the first Japanese character, or the line has no Japanese character, the first tab or full-width space separates front and back.
- Otherwise the cut depends on the word that touches the first Japanese character:
  - Japanese follows a space: cut at that space. `run <ja>` gives front `run`.
  - The word ends in two or more lowercase letters: cut where the Japanese starts. `look up<ja>` gives front `look up`; `New York<ja>` gives front `New York`.
  - Any other word belongs to the back as a whole. `T-shirt T<ja>` gives front `T-shirt` and back `T<ja>`; `the USA<ja>` gives front `the`.
  - If that would leave the front empty, cut where the Japanese starts instead.
- A full-width space after the first Japanese character is part of the back. `run <ja>U+3000<ja>` gives front `run`.
- A row that is too long, has only a front or only a back, or holds unrecognized characters is skipped with a warning. The other rows are still imported.
- The whole import is rejected only when the text exceeds 1 MiB or 5,000 rows.
- Importing a front that already exists in the deck overwrites its back without asking.

## Official decks and Notion sync

- Official deck names are unique, ignoring letter case.
- The sync finds its deck by the configured name. Renaming that deck in the admin screen makes the next sync create a new draft deck under the configured name.
- After a sync the official deck holds what Notion holds. A card added by hand to a synced official deck disappears on the next sync.
- Words inside Notion toggles, tables, headings and to-do lists are not imported, and no notice is given.
- When every word of a Notion page is rejected, or nothing can be read from the page, the official cards that came from that page are kept and the admin is notified.
- Merging an official deck into a learner's deck never deletes the learner's cards. A card with the same front takes the official back and position and keeps its learning progress.

## Accounts and access

- A user without a display name may only set the display name, read their own profile and delete their account. The server enforces this.
- A display name is visible to its owner and to admins only.
- Admins may read learners' content. The privacy policy says so.
- A learner cannot read or change another learner's data. A deck that belongs to someone else and a deck that does not exist give the same "not found" answer.
- A general user owns at most 5 decks. Admins are exempt, including when starter decks are distributed.
- A user who has no decks may receive the starter decks again.
- The last remaining admin cannot delete their own account.
