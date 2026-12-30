android.content.Context getPackageName getApplicationInfo getNoBackupFilesDir getCacheDir getFilesDir checkSelfPermission getContentResolver getSystemService(Ljava/lang/String;)Ljava/lang/Object; getResources getApplicationContext registerComponentCallbacks AUDIO_SERVICE INPUT_METHOD_SERVICE POWER_SERVICE
android.app.Activity requestPermissions setVolumeControlStream moveTaskToBack getWindow getWindowManager setRequestedOrientation isInPictureInPictureMode()Z? setPictureInPictureParams? getOnBackInvokedDispatcher? addContentView
java.io.File getAbsolutePath
android.content.Intent getAction
android.content.pm.ApplicationInfo nativeLibraryDir
android.content.pm.PackageManager PERMISSION_GRANTED
android.view.KeyCharacterMap load get(II)I
android.provider.Settings$System getInt(Landroid/content/ContentResolver;Ljava/lang/String;I)I SCREEN_BRIGHTNESS
android.media.AudioManager getStreamVolume getStreamMaxVolume setStreamVolume STREAM_MUSIC
android.os.PowerManager isPowerSaveMode
java.util.TimeZone getDefault getOffset(J)I
android.content.res.Resources getConfiguration
android.content.res.Configuration getLocales getLayoutDirection fontScale densityDpi screenWidthDp screenHeightDp uiMode UI_MODE_NIGHT_MASK UI_MODE_NIGHT_YES
android.os.LocaleList toLanguageTags
android.view.Window getDecorView setFlags getAttributes setAttributes
android.view.View onInitializeAccessibilityNodeInfo getLocationInWindow getLocationOnScreen getParent sendAccessibilityEvent performAccessibilityAction performHapticFeedback(I)Z <init>(Landroid/content/Context;)V setImportantForAccessibility setAccessibilityDelegate setSystemUiVisibility requestUnbufferedDispatch(I)V? getWidth getHeight requestApplyInsets setOnApplyWindowInsetsListener onApplyWindowInsets requestFocus()Z clearFocus getWindowToken LAYOUT_DIRECTION_RTL
android.view.View$AccessibilityDelegate -
android.view.View$OnApplyWindowInsetsListener -
android.view.WindowInsets getInsets(I)Landroid/graphics/Insets;? isVisible(I)Z?
android.view.WindowInsets$Type systemBars ime displayCutout
android.graphics.Insets left top right bottom
android.window.OnBackInvokedDispatcher registerOnBackInvokedCallback
android.window.OnBackInvokedCallback -
android.view.WindowManager getDefaultDisplay
android.view.WindowManager$LayoutParams preferredDisplayModeId screenBrightness FLAG_FULLSCREEN BRIGHTNESS_OVERRIDE_NONE
android.view.Display getMode getSupportedModes
android.view.Display$Mode getPhysicalWidth getPhysicalHeight getRefreshRate getModeId
android.app.PictureInPictureParams$Builder <init>()V setAspectRatio setAutoEnterEnabled? build
android.util.Rational <init>(II)V
android.view.InputDevice SOURCE_CLASS_POINTER
java.lang.System getProperty(Ljava/lang/String;)Ljava/lang/String; setProperty clearProperty
android.os.Build$VERSION SDK_INT
android.widget.EditText <init>(Landroid/content/Context;)V getText setSelection(I)V
android.widget.TextView setSingleLine(Z)V setInputType setImeOptions setText(Ljava/lang/CharSequence;)V length addTextChangedListener setOnEditorActionListener
android.text.Editable replace(IILjava/lang/CharSequence;)Landroid/text/Editable;
android.text.TextWatcher -
android.widget.TextView$OnEditorActionListener -
android.view.ViewGroup$LayoutParams <init>(II)V
android.view.inputmethod.InputMethodManager showSoftInput(Landroid/view/View;I)Z hideSoftInputFromWindow(Landroid/os/IBinder;I)Z
android.os.IBinder -
java.lang.CharSequence toString
android.os.Bundle -
android.view.accessibility.AccessibilityEvent obtain(I)Landroid/view/accessibility/AccessibilityEvent; setPackageName
android.view.accessibility.AccessibilityRecord setClassName getText setEnabled setSource(Landroid/view/View;I)V
android.view.ViewParent requestSendAccessibilityEvent
java.util.List add(Ljava/lang/Object;)Z
android.view.accessibility.AccessibilityNodeInfo obtain(Landroid/view/View;)Landroid/view/accessibility/AccessibilityNodeInfo; obtain(Landroid/view/View;I)Landroid/view/accessibility/AccessibilityNodeInfo; addChild(Landroid/view/View;I)V setParent(Landroid/view/View;)V setPackageName setClassName setText setVisibleToUser setEnabled setBoundsInParent setBoundsInScreen addAction(I)V setClickable setLongClickable setAccessibilityFocused setTextEntryKey(Z)V?
android.graphics.Rect <init>(IIII)V offset
