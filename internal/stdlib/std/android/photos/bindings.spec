# The classes of std/android/photos. Write bindings.fern again with
#   jnibind $ANDROID_HOME/platforms/android-34/android.jar bindings.spec
android.app.Activity startIntentSenderForResult(Landroid/content/IntentSender;ILandroid/content/Intent;III)V startActivity(Landroid/content/Intent;)V
android.app.PendingIntent getIntentSender
android.content.ContentResolver query(Landroid/net/Uri;[Ljava/lang/String;?Ljava/lang/String;[Ljava/lang/String;?Ljava/lang/String;)Landroid/database/Cursor; loadThumbnail(Landroid/net/Uri;Landroid/util/Size;Landroid/os/CancellationSignal;)Landroid/graphics/Bitmap;
android.content.Context getContentResolver
android.content.Intent <init>(Ljava/lang/String;)V setType setDataAndType putExtra(Ljava/lang/String;Landroid/os/Parcelable;)Landroid/content/Intent; putParcelableArrayListExtra addFlags createChooser(Landroid/content/Intent;Ljava/lang/CharSequence;)Landroid/content/Intent; FLAG_GRANT_READ_URI_PERMISSION
android.content.IntentSender -
android.database.Cursor moveToNext getString getLong getCount close
android.graphics.Bitmap getWidth getHeight getPixels
android.net.Uri parse
android.os.CancellationSignal -
android.os.Parcelable -
android.provider.MediaStore createTrashRequest(Landroid/content/ContentResolver;Ljava/util/Collection;Z)Landroid/app/PendingIntent;? getGeneration(Landroid/content/Context;Ljava/lang/String;)J
android.util.Size <init>(II)V
java.lang.CharSequence -
java.util.ArrayList <init>()V add(Ljava/lang/Object;)Z
java.util.Collection -
