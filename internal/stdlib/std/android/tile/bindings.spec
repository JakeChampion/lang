# The classes of std/android/tile. Write bindings.fern again with
#   jnibind $ANDROID_HOME/platforms/android-34/android.jar bindings.spec
android.service.quicksettings.TileService getQsTile
android.service.quicksettings.Tile setState setLabel setSubtitle? updateTile
