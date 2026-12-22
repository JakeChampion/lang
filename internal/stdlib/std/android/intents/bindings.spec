# The classes of std/android/intents. Write bindings.fern again with
#   jnibind $ANDROID_HOME/platforms/android-34/android.jar bindings.spec
android.app.Activity getIntent setIntent
android.content.Intent getAction getDataString getType getStringExtra getIntExtra getParcelableExtra(Ljava/lang/String;)Landroid/os/Parcelable; getBooleanExtra putExtra(Ljava/lang/String;Z)Landroid/content/Intent;
android.os.Parcelable -
