# The Java classes that app.fern calls through typed wrappers. Write
# bindings.fern again with
#   jnibind $ANDROID_HOME/platforms/android-34/android.jar bindings.spec
android.content.ContentResolver -
android.content.Context getContentResolver()Landroid/content/ContentResolver; getPackageName()Ljava/lang/String;
android.provider.Settings$Global getInt(Landroid/content/ContentResolver;Ljava/lang/String;I)I BOOT_COUNT
