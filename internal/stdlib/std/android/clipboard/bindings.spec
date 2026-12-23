# The classes of std/android/clipboard. Write bindings.fern again with
#   jnibind $ANDROID_HOME/platforms/android-34/android.jar bindings.spec
android.content.ClipData newPlainText(Ljava/lang/CharSequence;Ljava/lang/CharSequence;)Landroid/content/ClipData; getItemCount()I getItemAt(I)Landroid/content/ClipData$Item; getDescription()Landroid/content/ClipDescription;
android.content.ClipData$Item coerceToText(Landroid/content/Context;)Ljava/lang/CharSequence;
android.content.ClipDescription hasMimeType(Ljava/lang/String;)Z setExtras(Landroid/os/PersistableBundle;)V getExtras()Landroid/os/PersistableBundle; getTimestamp()J
android.content.ClipboardManager setPrimaryClip(Landroid/content/ClipData;)V getPrimaryClip()Landroid/content/ClipData; getPrimaryClipDescription()Landroid/content/ClipDescription; clearPrimaryClip()V?
android.content.Context getSystemService(Ljava/lang/String;)Ljava/lang/Object;
android.os.BaseBundle putBoolean(Ljava/lang/String;Z)V getBoolean(Ljava/lang/String;)Z
android.os.PersistableBundle <init>()V
java.lang.CharSequence toString()Ljava/lang/String;
