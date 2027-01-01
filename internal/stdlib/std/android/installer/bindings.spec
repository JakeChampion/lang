# The classes of std/android/installer. Write bindings.fern again with
#   jnibind $ANDROID_HOME/platforms/android-34/android.jar bindings.spec
android.content.Context getApplicationContext getClassLoader getPackageName getPackageManager sendBroadcast(Landroid/content/Intent;)V startActivity(Landroid/content/Intent;)V
android.content.BroadcastReceiver -
java.lang.Class newInstance
java.lang.ClassLoader loadClass(Ljava/lang/String;)Ljava/lang/Class;
java.lang.System getProperty(Ljava/lang/String;)Ljava/lang/String; setProperty
android.content.Intent <init>(Ljava/lang/String;)V setPackage getAction putExtra(Ljava/lang/String;Ljava/lang/String;)Landroid/content/Intent; getStringExtra getIntExtra getParcelableExtra(Ljava/lang/String;)Landroid/os/Parcelable; addFlags FLAG_ACTIVITY_NEW_TASK EXTRA_INTENT
android.content.IntentFilter <init>(Ljava/lang/String;)V addAction
android.os.Parcelable -
android.os.HandlerThread <init>(Ljava/lang/String;)V getLooper
java.lang.Thread start
android.os.Handler <init>(Landroid/os/Looper;)V
java.io.OutputStream write([BII)V close
android.content.pm.PackageManager getPackageInstaller getLaunchIntentForPackage
android.content.pm.PackageInstaller createSession openSession EXTRA_STATUS EXTRA_PACKAGE_NAME STATUS_PENDING_USER_ACTION STATUS_SUCCESS STATUS_FAILURE_BLOCKED STATUS_FAILURE_ABORTED STATUS_FAILURE_INVALID STATUS_FAILURE_CONFLICT STATUS_FAILURE_STORAGE STATUS_FAILURE_INCOMPATIBLE
android.content.pm.PackageInstaller$SessionParams <init>(I)V MODE_FULL_INSTALL
android.content.pm.PackageInstaller$Session openWrite fsync commit(Landroid/content/IntentSender;)V abandon close
android.app.PendingIntent getBroadcast getIntentSender FLAG_MUTABLE FLAG_UPDATE_CURRENT
