# The classes of std/android/calendar. Write bindings.fern again with
#   jnibind $ANDROID_HOME/platforms/android-34/android.jar bindings.spec
android.content.ContentResolver query(Landroid/net/Uri;[Ljava/lang/String;?Ljava/lang/String;[Ljava/lang/String;?Ljava/lang/String;)Landroid/database/Cursor;
android.content.Context getContentResolver
android.database.Cursor moveToNext getString getLong close
android.net.Uri parse
