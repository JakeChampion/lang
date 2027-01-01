# The classes of std/android/folder. Write bindings.fern again with
#   jnibind $ANDROID_HOME/platforms/android-34/android.jar bindings.spec
android.app.Activity startActivityForResult(Landroid/content/Intent;I)V
android.content.ContentResolver query(Landroid/net/Uri;[Ljava/lang/String;?Ljava/lang/String;[Ljava/lang/String;?Ljava/lang/String;)Landroid/database/Cursor; takePersistableUriPermission releasePersistableUriPermission
android.content.Context getContentResolver
android.content.Intent <init>(Ljava/lang/String;)V addFlags addCategory setType getData
android.database.Cursor moveToNext getString getLong close
android.net.Uri parse toString
android.provider.DocumentsContract buildChildDocumentsUriUsingTree buildDocumentUriUsingTree getTreeDocumentId
