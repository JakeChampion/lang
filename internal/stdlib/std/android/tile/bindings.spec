# The classes of std/android/tile. Write bindings.fern again with
#   jnibind $ANDROID_HOME/platforms/android-34/android.jar bindings.spec
android.app.PendingIntent getActivity(Landroid/content/Context;ILandroid/content/Intent;I)Landroid/app/PendingIntent;
android.content.Context getPackageManager getPackageName
android.content.Intent setAction
android.content.pm.PackageManager getLaunchIntentForPackage
android.service.quicksettings.TileService getQsTile startActivityAndCollapse(Landroid/app/PendingIntent;)V? startActivityAndCollapse(Landroid/content/Intent;)V
android.service.quicksettings.Tile setState setLabel setSubtitle? updateTile
