android.content.Context getClassLoader()Ljava/lang/ClassLoader; getSystemService(Ljava/lang/String;)Ljava/lang/Object;
android.bluetooth.BluetoothManager getAdapter()Landroid/bluetooth/BluetoothAdapter; openGattServer(Landroid/content/Context;Landroid/bluetooth/BluetoothGattServerCallback;)Landroid/bluetooth/BluetoothGattServer;
android.bluetooth.BluetoothAdapter getBluetoothLeAdvertiser()Landroid/bluetooth/le/BluetoothLeAdvertiser; getRemoteDevice(Ljava/lang/String;)Landroid/bluetooth/BluetoothDevice;
android.bluetooth.le.BluetoothLeAdvertiser startAdvertising(Landroid/bluetooth/le/AdvertiseSettings;Landroid/bluetooth/le/AdvertiseData;Landroid/bluetooth/le/AdvertiseData;Landroid/bluetooth/le/AdvertiseCallback;)V stopAdvertising(Landroid/bluetooth/le/AdvertiseCallback;)V
android.bluetooth.le.AdvertiseCallback -
android.bluetooth.le.AdvertiseSettings -
android.bluetooth.le.AdvertiseSettings$Builder <init>()V setAdvertiseMode(I)Landroid/bluetooth/le/AdvertiseSettings$Builder; setTxPowerLevel(I)Landroid/bluetooth/le/AdvertiseSettings$Builder; setConnectable(Z)Landroid/bluetooth/le/AdvertiseSettings$Builder; setTimeout(I)Landroid/bluetooth/le/AdvertiseSettings$Builder; build()Landroid/bluetooth/le/AdvertiseSettings;
android.bluetooth.le.AdvertiseData -
android.bluetooth.le.AdvertiseData$Builder <init>()V addServiceUuid(Landroid/os/ParcelUuid;)Landroid/bluetooth/le/AdvertiseData$Builder; setIncludeDeviceName(Z)Landroid/bluetooth/le/AdvertiseData$Builder; build()Landroid/bluetooth/le/AdvertiseData;
android.os.ParcelUuid fromString(Ljava/lang/String;)Landroid/os/ParcelUuid;
android.bluetooth.BluetoothDevice getAddress()Ljava/lang/String;
android.bluetooth.BluetoothGattServerCallback -
android.bluetooth.BluetoothGattServer addService(Landroid/bluetooth/BluetoothGattService;)Z getService(Ljava/util/UUID;)Landroid/bluetooth/BluetoothGattService; sendResponse(Landroid/bluetooth/BluetoothDevice;III[B)Z notifyCharacteristicChanged(Landroid/bluetooth/BluetoothDevice;Landroid/bluetooth/BluetoothGattCharacteristic;Z)Z cancelConnection(Landroid/bluetooth/BluetoothDevice;)V close()V
android.bluetooth.BluetoothGattService <init>(Ljava/util/UUID;I)V addCharacteristic(Landroid/bluetooth/BluetoothGattCharacteristic;)Z getUuid()Ljava/util/UUID; getCharacteristic(Ljava/util/UUID;)Landroid/bluetooth/BluetoothGattCharacteristic;
android.bluetooth.BluetoothGattCharacteristic <init>(Ljava/util/UUID;II)V addDescriptor(Landroid/bluetooth/BluetoothGattDescriptor;)Z setValue([B)Z getUuid()Ljava/util/UUID; getService()Landroid/bluetooth/BluetoothGattService;
android.bluetooth.BluetoothGattDescriptor <init>(Ljava/util/UUID;I)V getUuid()Ljava/util/UUID; getCharacteristic()Landroid/bluetooth/BluetoothGattCharacteristic;
java.util.UUID fromString(Ljava/lang/String;)Ljava/util/UUID; toString()Ljava/lang/String;
java.lang.Class newInstance()Ljava/lang/Object;
java.lang.ClassLoader loadClass(Ljava/lang/String;)Ljava/lang/Class;
