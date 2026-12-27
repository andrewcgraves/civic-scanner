Varied: seeking by slider and by sentence, playing to the end, keyboard only, and phone width inside the full controls

| Rule | What it did | Result |
| --- | --- | --- |
| Exactly one sentence is highlighted while the player is open, and none when it is closed | chose a sentence, jumped to the end, played again, closed and resumed | pass |
| The time in the player matches the audio | read both after each jump, at the end and after resuming | pass |
| Listen, Pause and Resume from match what the audio is doing | read the button after playing, reaching the end, closing at 2:02 and resuming | pass |
| After Close player, focus is on the button in the meeting's links | closed the player at desktop width and pressed Enter, which resumed | pass |
| Choosing a time under On this page scrolls without moving the audio | chose 1:30:00 while playing; the player offered the way back | pass |
| Choosing a point on the position slider moves the audio there | clicked the middle of the slider at desktop width; it did nothing. Inside the phone's full controls the same click worked | fail |

**At desktop width the lower half of the position slider ignores clicks** The player's row of controls lies on top of the slider from its middle down. Clicking on or just below the line does nothing; clicking just above it seeks, and so do the keyboard's arrow, Home and End keys. Expected: the whole slider responds.
