# Story Deck for Android

Story Deck is an independent Fern companion for Yoto players. The family library
shows cover art for purchased cards, linked cards, Make Your Own cards, saved
podcasts, and saved radio. Select an online player to play a title and see
its current track. Select **This phone** to stream audio on your Android device.
You can pause, resume, or stop playback from Story Deck.

The look is the dot-matrix style of [Fern Files](../files/README.md). The
background is black, or a light grey in the light theme. Red marks a filled button, a
selected item, and an item that is live. The label of each other button is white,
or black in the light theme. The titles are words of round dots.
A title that does not fit in dots is in the text font. The theme and the dots
are in `../look_ui.fern`.

## Browse and search

- Swipe the collection filters to find **My Cards**, **Playlists**, **Club
  Collection**, **Sleep Sounds**, **Podcasts**, and **Radio**.
- Select **Filters** next to the search box to filter by a Yoto family group.
  **Filters** also has the sort order, the cover size, and **Downloaded only**.

Search stays at the top as you scroll past the Library header. The Club
Collection filter shows the Club titles that Yoto returns in your library.

- Use the search box to find titles, authors, narrators, chapters, tracks, and
  episodes. Story Deck reads track information in the background and shows the
  progress. The search covers the information that Yoto returns for your library.
  Story Deck saves the index for the next time you open the app. Results show
  the words that match and group cards, tracks, episodes, and radio stations.
- Select **Titles**, **Chapters**, or **Tracks** to narrow the search. The result
  shows the name and artwork of the chapter or track when Yoto supplies it.

In **Filters**, select **Covers** to see more cards on one screen. When you
return from a card, Library restores your search, filters, and scroll position.
Select the playback device at the top of Library or in the playback bar
to change where a card plays.

## Personal collections

Open **Filters** in **Library** and select **New collection**.
Name the collection and choose the cards to include. Saves include the
current category, download filter, and search scope. Leave the card list
empty to save only the filters. Collections stay on this phone.

- Tap a cover to open its card and scroll through its tracks. Select **Play**
  beside a track to start there when Yoto provides its playback keys.
- Open **More** and select **Refresh** to update the library.
  Refresh also retries the track index.

## Listen offline

- While online, select **Download** under a cover in **Library** or
  **Download** on the card. To save the library at once, open
  **Downloads** and select **Download all cards**.
- Turn on **Downloaded only** in the Library **Filters** to see the cards saved
  on the phone.
  Story Deck uses saved audio first.
- Use **Choose cards to download** to select a batch and see its estimated size
  and duration. The queue resumes after you close Story Deck.

- In **Downloads**, select **Wi-Fi only** to wait for a Wi-Fi connection.
  Select **Pause** beside a card to keep it out of the active queue.
  Select **Resume** to continue it or **Move first** to change the queue order.

- Failed tracks retry on Wi-Fi. Select **Retry track** to try again now.
  Each cover shows the current download status when a download exists.

- Select **Check saved files and storage** to see the space used by each
  downloaded card.

- Open **Library** with airplane mode on to browse and search the saved titles.
  Story Deck saves the track index and caches cover and track artwork.

- Open **Downloads** to play the saved audio without a connection. To delete a
  download, open its track list and select **Remove download**, then
  **Confirm removal**.
- Open **Chapter downloads** on a card to save or play one chapter.
- Open **Storage budget** in **Downloads** to set a budget, protect downloads,
  and review removal suggestions. Story Deck asks before it removes a download.

Story Deck can save cards when Yoto gives the signed-in account complete audio
files. Live streams, previews, cards with subscription access, and cards marked
`onlineOnly` are unavailable for download.

## Queue and travel

- Select **Play next** on a card to add it to the phone queue.
- In **Queue**, select **New trip playlist**. Name the trip and add cards. Hold and
  drag a card to change its order. Story Deck shows the total known duration.
- Open **Trip dashboard** to see which cards are ready. The dashboard
  shows the known size of the remaining downloads. Select **Download missing**
  to start them. Select **Repair** if a saved card has a missing track.

- Select **Test offline playback** to play a short sample from a saved card.
  Select **Check again** after downloads finish.
- Open **Car Mode** in **Queue** for large playback controls and to play saved
  titles from a trip. **Find by time** suggests saved titles and episodes that
  fit. It uses the remaining time when you have a saved position.
- Use **Story Deck** in Android Auto to browse downloaded cards and control
  playback.

## Listening and home-screen shortcuts

- Open **Listening profiles** in **More** to create or switch
  profiles. Each profile saves its own progress, bookmarks, history, and
  favourites. Downloads are shared on the phone.

- Select **Listening history** in **More** to see recent cards and their
  progress. Select **Bookmark this spot** in **Queue** to save a named position.
- Use **Pin to home screen** on a card or **Pin trip to home screen**
  in a saved trip. Select **Pin resume** in **Queue** to add a shortcut
  to your latest position.

- Select **Stop at end of chapter** in **Queue** for a phone sleep timer.
  Enable **Fade out at the end** for a gradual stop. At normal speed, Story
  Deck prepares the next track for gapless playback. If you resume after a
  two-minute pause, playback goes back up to ten seconds.

- Set up a **Bedtime routine** in **More** for each listening profile.
  Choose a story, a sleep sound, and how long the sound plays.
- Add favourite cards from Library. Open **More** and select
  **Kids mode**. Set a parent PIN the first time. **Surprise me** plays
  a downloaded favourite from the current profile. Select **Grown-ups**
  and enter the PIN to return to the full app.

## Now playing

Select the playback bar to see the current track, its position, and its
artwork. On the phone, use the position slider and choose a playback speed.
Use **Continue on this phone** or select a Yoto player from the same screen
to move playback. The transfer uses the chapter, track, and position.

For phone playback, swipe down to the Android media panel for the track art and
playback controls. The panel stays available when you pause. The controls work
with Paper and other Android launchers.

Select **Now playing** on **Players**. Move the volume slider or set a sleep
timer. Story Deck sends the volume when the slider stops.

Select **Dim night display to 5% over 2 minutes** on a selected player to
lower its night brightness for bedtime. Story Deck lowers the night brightness
by 1% for each step, and it spaces the steps across 2 minutes. The day
brightness does not change.

Keep Story Deck open while the night display goes dim. Clear the box to restore
the night brightness from before. This needs `family:devices:manage`, as the
player settings do.
The view shows the battery, free storage, and download activity when the
player reports them.

## Library tools

Open **More**. The tools are under **Library**.

- **Scan a card** reads a Yoto tag on an Android phone with NFC. Open an
  available card directly or pass the scanned link to Yoto to add the card.

- Open **NFC cards and stickers** and turn on **Tap to play saved cards**. Link an NFC sticker to a
  saved title or bedtime routine. Select **Start NFC scan** to use it.

- **Create a playlist** records or imports audio to make new chapters. Edit
  the title, order, and cover. Select **Edit audio** on a chapter. You can trim
  the audio, split it, or match the volume of its parts. The editor keeps the
  original file and accepts WAV, MP3, and AAC in M4A. Use Yoto to link the
  playlist to a physical card.

- Select **Import audio** to browse folders in Android Files. Select one or more
  audio files. Story Deck adds each file as a chapter.

- **Discover** shows the collections in your library and new cards in the
  UK Yoto shop. Play previews when Yoto supplies them.
- **Player and family setup** opens Yoto to connect a player to Wi-Fi or
  accept a family invitation. Return to Story Deck and refresh to see the changes.

To edit playlists and family groups, enable `user:content:manage` and
`family:library:manage` in the Yoto developer dashboard. Then select
**Authorize library editing** in **More**.

## Change player settings

Open **Players** and select **Settings** next to a player. Edit the day and night
display brightness, nightlight color, volume limits, or schedule. The available
controls depend on the player. You can also set Bluetooth preferences, when the
display dims, automatic power-off, clock format, alarms, and right button
shortcuts. Pick a service or choose a track from your library for a shortcut.

Type a time, or use the buttons below it to move it by an hour or by
15 minutes.

Tap **Choose** next to Morning light or Nightlight to preview a colour.
Adjust hue, saturation, and brightness, then select **Use colour**.
Select **Save** to send the changes to Yoto.

Enable `family:devices:manage` for the public client. If Story Deck prompts you to
reconnect, sign in again to grant the new permission.

## Connect an account

1. Create a **Public Client** in the [Yoto developer dashboard](https://dashboard.yoto.dev/).
2. Add `http://127.0.0.1:8787/callback` as a redirect URL for the client.
3. Enter the public client ID in Story Deck and tap **Connect to Yoto**.
4. Sign in and grant access in the browser. Return to Story Deck when the
   browser receives the sign-in response.

Enable `family:library:view` for the public client to read the family library.
Story Deck also requests access to Make Your Own cards and player playback.
Sign in once after an upgrade to grant `offline_access`. Story Deck uses
Android Keystore to save the refresh token on this device. It restores the
session when you open the app. Open **More** and select **Sign out**, then
**Confirm sign out**, to clear the saved session, the library, and downloads.

## Build and test

Run these commands from the repository root.

```sh
make build
./bin/fern -apk story-deck.apk examples/android/yoto/app.fern
adb install -r story-deck.apk
go test ./internal/testing/e2e -run '^TestAndroidStoryDeck'
```

The [nightly release](https://github.com/JakeChampion/lang/releases/tag/nightly) has a signed `fern-story-deck.apk` from `main`. Each nightly uses the same key, so it installs over the one before it.

The host tests cover account sign-in, library navigation, track search,
download recovery, and player settings in the UI simulator. The large-library
test reports search and scroll times for a fixture of 1,501 cards. The removal
test measures a 52-track deletion while a second card downloads in the simulator.

Live downloads and player settings require a registered public client and access
to a Yoto account.

Set `STORY_DECK_ICON` to the path of `icon.png` when you run `deck_test.fern` to
write the launcher icon from `launcher_icon.fern`.

- [Yoto public-client sign-in](https://yoto.dev/authentication/headless-cli-auth/)
- [Yoto library permissions](https://yoto.dev/authentication/scopes/)
- [Yoto player and playback commands](https://yoto.dev/players-mqtt/mqtt-docs/)
- [Yoto player status](https://yoto.dev/players-mqtt/getting-player-status/)
- [Yoto content and playable URLs](https://yoto.dev/api/content/getcontent/)
- [Yoto device configuration](https://yoto.dev/api/devices/updatedeviceconfig/)
- [Yoto family library groups](https://yoto.dev/api/family-library-groups/getgroups/)
- [Upload playlist audio](https://yoto.dev/myo/uploading-to-cards/)
- [Set up a Yoto Player or Mini](https://support.yotoplay.com/en_gb/how-to-set-up-your-yoto-player-or-mini-ryCTOYjmMl)
