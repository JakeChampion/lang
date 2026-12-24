# The classes of std/android/nfc. Write bindings.fern again with
#   jnibind $ANDROID_HOME/platforms/android-34/android.jar bindings.spec
android.content.Context getClassLoader()Ljava/lang/ClassLoader;
android.app.Activity -
android.os.Bundle -
android.nfc.NfcAdapter getDefaultAdapter(Landroid/content/Context;)Landroid/nfc/NfcAdapter; isEnabled()Z enableReaderMode(Landroid/app/Activity;Landroid/nfc/NfcAdapter$ReaderCallback;ILandroid/os/Bundle;)V disableReaderMode(Landroid/app/Activity;)V
android.nfc.NfcAdapter$ReaderCallback -
android.nfc.Tag getId()[B getTechList()[Ljava/lang/String;
android.nfc.tech.TagTechnology connect()V close()V isConnected()Z
android.nfc.tech.IsoDep get(Landroid/nfc/Tag;)Landroid/nfc/tech/IsoDep; transceive([B)[B getHistoricalBytes()[B getHiLayerResponse()[B setTimeout(I)V
android.nfc.tech.NfcA get(Landroid/nfc/Tag;)Landroid/nfc/tech/NfcA; transceive([B)[B getAtqa()[B getSak()S
android.nfc.tech.NfcB get(Landroid/nfc/Tag;)Landroid/nfc/tech/NfcB; transceive([B)[B getApplicationData()[B getProtocolInfo()[B
android.nfc.tech.NfcF get(Landroid/nfc/Tag;)Landroid/nfc/tech/NfcF; transceive([B)[B getManufacturer()[B getSystemCode()[B
android.nfc.tech.NfcV get(Landroid/nfc/Tag;)Landroid/nfc/tech/NfcV; transceive([B)[B getDsfId()B getResponseFlags()B
android.nfc.tech.MifareUltralight get(Landroid/nfc/Tag;)Landroid/nfc/tech/MifareUltralight; transceive([B)[B getType()I
android.nfc.tech.Ndef get(Landroid/nfc/Tag;)Landroid/nfc/tech/Ndef; getCachedNdefMessage()Landroid/nfc/NdefMessage; getType()Ljava/lang/String; getMaxSize()I isWritable()Z canMakeReadOnly()Z writeNdefMessage(Landroid/nfc/NdefMessage;)V makeReadOnly()Z
android.nfc.tech.NdefFormatable get(Landroid/nfc/Tag;)Landroid/nfc/tech/NdefFormatable; format(Landroid/nfc/NdefMessage;)V
android.nfc.NdefMessage <init>([B)V toByteArray()[B
java.lang.Class newInstance()Ljava/lang/Object;
java.lang.ClassLoader loadClass(Ljava/lang/String;)Ljava/lang/Class;
