# The classes of std/android/intents. Write bindings.fern again with
#   jnibind $ANDROID_HOME/platforms/android-34/android.jar bindings.spec
android.app.Activity getIntent setIntent startActivity(Landroid/content/Intent;)V
android.content.Intent <init>(Ljava/lang/String;Landroid/net/Uri;)V addCategory getAction getDataString getType getCharSequenceExtra getIntExtra getParcelableExtra(Ljava/lang/String;)Landroid/os/Parcelable; getBooleanExtra putExtra(Ljava/lang/String;Z)Landroid/content/Intent; putExtra(Ljava/lang/String;Ljava/lang/String;)Landroid/content/Intent; putExtra(Ljava/lang/String;I)Landroid/content/Intent; putExtra(Ljava/lang/String;J)Landroid/content/Intent; setType createChooser(Landroid/content/Intent;Ljava/lang/CharSequence;)Landroid/content/Intent;
android.os.Parcelable -
android.content.Context getContentResolver
android.content.ContentResolver openFileDescriptor(Landroid/net/Uri;Ljava/lang/String;)Landroid/os/ParcelFileDescriptor; getType(Landroid/net/Uri;)Ljava/lang/String; query(Landroid/net/Uri;[Ljava/lang/String;Ljava/lang/String;[Ljava/lang/String;Ljava/lang/String;)Landroid/database/Cursor;
android.net.Uri parse
android.os.ParcelFileDescriptor detachFd
android.database.Cursor moveToFirst getColumnIndex getString close
