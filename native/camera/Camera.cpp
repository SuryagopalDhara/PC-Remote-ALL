// PC Remote 1.8, Windows 11 Media Foundation software camera, x64.
// Frame Server receives fixed-size raw NV12. It never parses phone JPEGs,
// opens a network socket, reads credentials or receives microphone audio.
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <sddl.h>
#include <mfapi.h>
#include <mfidl.h>
#include <mfvirtualcamera.h>
#include <mferror.h>
#include <ks.h>
#include <ksproxy.h>
#include <ksmedia.h>
#include <strmif.h>

static const GUID sourceId={0x87822cd6,0x4bd1,0x44ae,{0xab,0x44,0x1a,0x6f,0xac,0xb7,0x4c,0x22}};
static const wchar_t sourceName[]=L"{87822CD6-4BD1-44AE-AB44-1A6FACB74C22}";
static const wchar_t pipeName[]=L"\\\\.\\pipe\\Sursite.PCRemote.Camera.87822CD6";
static constexpr DWORD width=1280,height=720,bytes=width*height*3/2,fps=25;
static volatile LONG instances=0;
#define CHECK(f) do{HRESULT h_=(f); if(FAILED(h_))return h_;}while(0)
#define NEED(p) do{if(!(p))return E_POINTER;}while(0)
#define API extern "C" __declspec(dllexport) HRESULT __stdcall
void* operator new(size_t n){return HeapAlloc(GetProcessHeap(),HEAP_ZERO_MEMORY|HEAP_GENERATE_EXCEPTIONS,n);}
void operator delete(void* p) noexcept{if(p)HeapFree(GetProcessHeap(),0,p);}
void operator delete(void* p,size_t) noexcept{operator delete(p);}
template<class T> struct Ref{
 T* p=nullptr;
 T* operator->() const{return p;}
 T** out(){reset();return &p;}
 void reset(T* v=nullptr){if(v)v->AddRef();auto old=p;p=v;if(old)old->Release();}
 HRESULT copy(T** target){NEED(target);*target=p;if(!p)return MF_E_SHUTDOWN;p->AddRef();return S_OK;}
 Ref()=default;
 Ref(const Ref&)=delete;
 ~Ref(){reset();}
};
struct Guard{
 SRWLOCK* ptr;
 Guard(SRWLOCK& lock):ptr(&lock){AcquireSRWLockExclusive(ptr);}
 ~Guard(){ReleaseSRWLockExclusive(ptr);}
};
struct Counted{
 volatile LONG refs=1;
 SRWLOCK lock=SRWLOCK_INIT;
 Counted(){InterlockedIncrement(&instances);}
 ~Counted(){InterlockedDecrement(&instances);}
};
#define LIFE \
 ULONG STDMETHODCALLTYPE AddRef() override{return InterlockedIncrement(&refs);} \
 ULONG STDMETHODCALLTYPE Release() override{ULONG n=InterlockedDecrement(&refs);if(!n)delete this;return n;}
#define QUERY(first) HRESULT STDMETHODCALLTYPE QueryInterface(REFIID id,void** result) override{NEED(result);*result=nullptr; if(id==IID_IUnknown||id==__uuidof(first))*result=static_cast<first*>(this);
#define ALSO(t) else if(id==__uuidof(t))*result=static_cast<t*>(this);
#define ENDQUERY else return E_NOINTERFACE; AddRef();return S_OK;}

// Thread-safe queue stays alive during pending GetEvent calls. Shutdown unblocks them.
#define EVENTS \
 Ref<IMFMediaEventQueue> queue; \
 STDMETHODIMP BeginGetEvent(IMFAsyncCallback* cb,IUnknown* s) override{return queue->BeginGetEvent(cb,s);} \
 STDMETHODIMP EndGetEvent(IMFAsyncResult* r,IMFMediaEvent** e) override{return queue->EndGetEvent(r,e);} \
 STDMETHODIMP GetEvent(DWORD f,IMFMediaEvent** e) override{return queue->GetEvent(f,e);} \
 STDMETHODIMP QueueEvent(MediaEventType t,REFGUID g,HRESULT h,const PROPVARIANT* v) override{return queue->QueueEventParamVar(t,g,h,v);}
#define KSCONTROL \
 STDMETHODIMP KsProperty(PKSPROPERTY,ULONG,LPVOID,ULONG,ULONG* n) override{if(n)*n=0;return HRESULT_FROM_WIN32(ERROR_SET_NOT_FOUND);} \
 STDMETHODIMP KsMethod(PKSMETHOD,ULONG,LPVOID,ULONG,ULONG* n) override{if(n)*n=0;return HRESULT_FROM_WIN32(ERROR_SET_NOT_FOUND);} \
 STDMETHODIMP KsEvent(PKSEVENT,ULONG,LPVOID,ULONG,ULONG* n) override{if(n)*n=0;return HRESULT_FROM_WIN32(ERROR_SET_NOT_FOUND);}

struct VideoPipe {
 HANDLE h=INVALID_HANDLE_VALUE;
 ULONGLONG last=0;
 BYTE data[bytes];
 void clear(){
  memset(data,16,width*height);
  memset(data+width*height,128,bytes-width*height);
 }
 VideoPipe(){clear();}
 ~VideoPipe(){close();}
 void close(){if(h!=INVALID_HANDLE_VALUE)CloseHandle(h);h=INVALID_HANDLE_VALUE;last=0;clear();}
 void read(){
  if(h==INVALID_HANDLE_VALUE){
   h=CreateFileW(pipeName,GENERIC_READ,0,nullptr,OPEN_EXISTING,
     SECURITY_SQOS_PRESENT|SECURITY_ANONYMOUS,nullptr);
   if(h==INVALID_HANDLE_VALUE)return;
  }
  for(int i=0;i<3;i++){
   DWORD n=0;
   if(!PeekNamedPipe(h,nullptr,0,nullptr,&n,nullptr)){close();return;}
   if(n<bytes)break;
   if(!ReadFile(h,data,bytes,&n,nullptr)||n!=bytes){close();return;}
   last=GetTickCount64();
  }
  if(last && GetTickCount64()-last>1200){clear();last=0;}
 }
};

struct Stream final:IMFMediaStream2,IKsControl,Counted{
 LIFE EVENTS KSCONTROL
 QUERY(IMFMediaStream2) ALSO(IMFMediaStream) ALSO(IMFMediaEventGenerator) ALSO(IKsControl) ENDQUERY
 Ref<IMFStreamDescriptor> desc;
 Ref<IMFMediaSource> parent;
 Ref<IMFAttributes> props;
 Ref<IMFMediaType> type;
 Ref<IMFVideoSampleAllocator> alloc;
 MF_STREAM_STATE state=MF_STREAM_STATE_STOPPED;
 bool initialized=false;
 ULONGLONG next=0;
 VideoPipe pipe;
 HRESULT init(){
  CHECK(MFCreateEventQueue(queue.out()));
  CHECK(MFCreateAttributes(props.out(),5));
  CHECK(props->SetGUID(MF_DEVICESTREAM_STREAM_CATEGORY,PINNAME_VIDEO_CAPTURE));
  CHECK(props->SetUINT32(MF_DEVICESTREAM_STREAM_ID,0));
  CHECK(props->SetUINT32(MF_DEVICESTREAM_FRAMESERVER_SHARED,TRUE));
  CHECK(props->SetUINT32(MF_DEVICESTREAM_ATTRIBUTE_FRAMESOURCE_TYPES,MFFrameSourceTypes_Color));
  CHECK(MFCreateMediaType(type.out()));
  CHECK(type->SetGUID(MF_MT_MAJOR_TYPE,MFMediaType_Video));
  CHECK(type->SetGUID(MF_MT_SUBTYPE,MFVideoFormat_NV12));
  CHECK(MFSetAttributeSize(type.p,MF_MT_FRAME_SIZE,width,height));
  CHECK(MFSetAttributeRatio(type.p,MF_MT_FRAME_RATE,fps,1));
  CHECK(MFSetAttributeRatio(type.p,MF_MT_PIXEL_ASPECT_RATIO,1,1));
  CHECK(type->SetUINT32(MF_MT_INTERLACE_MODE,MFVideoInterlace_Progressive));
  CHECK(type->SetUINT32(MF_MT_ALL_SAMPLES_INDEPENDENT,TRUE));
  CHECK(type->SetUINT32(MF_MT_FIXED_SIZE_SAMPLES,TRUE));
  CHECK(type->SetUINT32(MF_MT_DEFAULT_STRIDE,width));
  CHECK(type->SetUINT32(MF_MT_SAMPLE_SIZE,bytes));
  CHECK(type->SetUINT32(MF_MT_AVG_BITRATE,bytes*fps*8));
  CHECK(type->SetUINT32(MF_MT_YUV_MATRIX,MFVideoTransferMatrix_BT601));
  CHECK(type->SetUINT32(MF_MT_VIDEO_NOMINAL_RANGE,MFNominalRange_16_235));
  CHECK(MFCreateStreamDescriptor(0,1,&type.p,desc.out()));
  Ref<IMFMediaTypeHandler> types;
  CHECK(desc->GetMediaTypeHandler(types.out()));
  return types->SetCurrentMediaType(type.p);
 }
 HRESULT allocator(IUnknown* a){
  Guard g(lock);if(initialized)return MF_E_INVALIDREQUEST;
  if(!a){alloc.reset();return S_OK;}
  return a->QueryInterface(IID_PPV_ARGS(alloc.out()));
 }
 void shutdown(){
  Guard g(lock);state=MF_STREAM_STATE_STOPPED;
  pipe.close();
  if(initialized)alloc->UninitializeSampleAllocator();
  initialized=false;alloc.reset();queue->Shutdown();parent.reset();
 }
 STDMETHODIMP GetMediaSource(IMFMediaSource** p)override{Guard g(lock);return parent.copy(p);}
 STDMETHODIMP GetStreamDescriptor(IMFStreamDescriptor** p)override{return desc.copy(p);}
 STDMETHODIMP GetStreamState(MF_STREAM_STATE* p)override{NEED(p);Guard g(lock);*p=state;return S_OK;}
 STDMETHODIMP SetStreamState(MF_STREAM_STATE value)override{
  Guard g(lock);if(!parent.p)return MF_E_SHUTDOWN;
  if(value==state)return S_OK;
  if(value==MF_STREAM_STATE_RUNNING){
   if(!initialized && alloc.p){CHECK(alloc->InitializeSampleAllocator(8,type.p));initialized=true;}
   next=0;state=value;return QueueEvent(MEStreamStarted,GUID_NULL,S_OK,nullptr);
  }
  if(value==MF_STREAM_STATE_PAUSED){state=value;return QueueEvent(MEStreamPaused,GUID_NULL,S_OK,nullptr);}
  if(value!=MF_STREAM_STATE_STOPPED)return MF_E_INVALID_STATE_TRANSITION;
  if(initialized)alloc->UninitializeSampleAllocator();
  initialized=false;state=value;pipe.close();return QueueEvent(MEStreamStopped,GUID_NULL,S_OK,nullptr);
 }
 STDMETHODIMP RequestSample(IUnknown* token)override{
  Guard g(lock);
  if(!parent.p)return MF_E_SHUTDOWN;
  if(state!=MF_STREAM_STATE_RUNNING)return MF_E_INVALIDREQUEST;
  auto now=GetTickCount64();
  if(next>now && next-now<=40)Sleep((DWORD)(next-now));
  next=GetTickCount64()+1000/fps;
  Ref<IMFSample> sample;Ref<IMFMediaBuffer> buf;
  if(initialized){
   CHECK(alloc->AllocateSample(sample.out()));CHECK(sample->GetBufferByIndex(0,buf.out()));
  }else{
   CHECK(MFCreateSample(sample.out()));CHECK(MFCreateMemoryBuffer(bytes,buf.out()));CHECK(sample->AddBuffer(buf.p));
  }
  pipe.read();
  Ref<IMF2DBuffer> surface;
  if(SUCCEEDED(buf->QueryInterface(IID_PPV_ARGS(surface.out())))){
   CHECK(surface->ContiguousCopyFrom(pipe.data,bytes));
  }else{
   BYTE* dst=nullptr;DWORD cap=0;CHECK(buf->Lock(&dst,&cap,nullptr));
   if(cap>=bytes)memcpy(dst,pipe.data,bytes);
   buf->Unlock();
   if(cap<bytes)return MF_E_BUFFERTOOSMALL;
  }
  CHECK(buf->SetCurrentLength(bytes));
  CHECK(sample->SetUINT32(MFSampleExtension_CleanPoint,TRUE));
  CHECK(sample->SetSampleTime(MFGetSystemTime()));
  CHECK(sample->SetSampleDuration(10000000/fps));
  if(token)CHECK(sample->SetUnknown(MFSampleExtension_Token,token));
  else sample->DeleteItem(MFSampleExtension_Token);
  return queue->QueueEventParamUnk(MEMediaSample,GUID_NULL,S_OK,sample.p);
 }
};

struct Source final:IMFMediaSourceEx,IMFGetService,IMFSampleAllocatorControl,IKsControl,Counted{
 LIFE EVENTS KSCONTROL
 QUERY(IMFMediaSourceEx) ALSO(IMFMediaSource) ALSO(IMFMediaEventGenerator) ALSO(IMFGetService) ALSO(IMFSampleAllocatorControl) ALSO(IKsControl) ENDQUERY
 Ref<IMFAttributes> props;
 Ref<IMFPresentationDescriptor> pd;
 Ref<Stream> stream;
 bool stopped=false,announced=false;
 HRESULT init(IMFAttributes* attrs){
  CHECK(MFCreateEventQueue(queue.out()));
  CHECK(MFCreateAttributes(props.out(),8));
  CHECK(attrs->CopyAllItems(props.p));
  Ref<IMFSensorProfileCollection> collection;Ref<IMFSensorProfile> legacy;
  CHECK(MFCreateSensorProfileCollection(collection.out()));
  CHECK(MFCreateSensorProfile(KSCAMERAPROFILE_Legacy,0,nullptr,legacy.out()));
  CHECK(legacy->AddProfileFilter(0,L"((RES==;FRT<=30,1;SUT==))"));
  CHECK(collection->AddProfile(legacy.p));
  CHECK(props->SetUnknown(MF_DEVICEMFT_SENSORPROFILE_COLLECTION,collection.p));
  stream.p=new Stream();
  CHECK(stream->init());
  CHECK(MFCreatePresentationDescriptor(1,&stream->desc.p,pd.out()));
  CHECK(pd->SelectStream(0));
  stream->parent.reset(this);return S_OK;
 }
 STDMETHODIMP CreatePresentationDescriptor(IMFPresentationDescriptor** p)override{
  NEED(p);Guard g(lock);if(stopped)return MF_E_SHUTDOWN;return pd->Clone(p);
 }
 STDMETHODIMP GetCharacteristics(DWORD* p)override{NEED(p);*p=MFMEDIASOURCE_IS_LIVE;return S_OK;}
 STDMETHODIMP Pause()override{return MF_E_INVALID_STATE_TRANSITION;}
 STDMETHODIMP Start(IMFPresentationDescriptor* requested,const GUID* format,const PROPVARIANT* position)override{
  NEED(requested);NEED(position);Guard g(lock);if(stopped)return MF_E_SHUTDOWN;
  if(format&&*format!=GUID_NULL)return MF_E_UNSUPPORTED_TIME_FORMAT;
  BOOL use=FALSE;Ref<IMFStreamDescriptor> sd;
  CHECK(requested->GetStreamDescriptorByIndex(0,&use,sd.out()));
  DWORD id=0;CHECK(sd->GetStreamIdentifier(&id));if(id!=0||!use)return MF_E_INVALIDREQUEST;
  CHECK(queue->QueueEventParamUnk(announced?MEUpdatedStream:MENewStream,GUID_NULL,S_OK,static_cast<IMFMediaStream2*>(stream.p)));
  announced=true;CHECK(stream->SetStreamState(MF_STREAM_STATE_RUNNING));
  PROPVARIANT v={};v.vt=VT_I8;v.hVal.QuadPart=MFGetSystemTime();
  return QueueEvent(MESourceStarted,GUID_NULL,S_OK,&v);
 }
 STDMETHODIMP Stop()override{
  Guard g(lock);if(stopped)return MF_E_SHUTDOWN;
  CHECK(stream->SetStreamState(MF_STREAM_STATE_STOPPED));
  return QueueEvent(MESourceStopped,GUID_NULL,S_OK,nullptr);
 }
 STDMETHODIMP Shutdown()override{
  Guard g(lock);if(stopped)return S_OK;stopped=true;
  stream->shutdown();queue->Shutdown();return S_OK;
 }
 STDMETHODIMP GetSourceAttributes(IMFAttributes** p)override{return props.copy(p);}
 STDMETHODIMP GetStreamAttributes(DWORD id,IMFAttributes** p)override{return id?MF_E_INVALIDSTREAMNUMBER:stream->props.copy(p);}
 // This source writes CPU NV12. Keep the supplied allocator in system memory.
 STDMETHODIMP SetD3DManager(IUnknown*)override{Guard g(lock);return stopped?MF_E_SHUTDOWN:S_OK;}
 STDMETHODIMP GetService(REFGUID,REFIID,void** p)override{if(p)*p=nullptr;return MF_E_UNSUPPORTED_SERVICE;}
 STDMETHODIMP SetDefaultAllocator(DWORD id,IUnknown* p)override{return id?MF_E_INVALIDSTREAMNUMBER:stream->allocator(p);}
 STDMETHODIMP GetAllocatorUsage(DWORD id,DWORD* input,MFSampleAllocatorUsage* use)override{
  NEED(input);NEED(use);if(id)return MF_E_INVALIDSTREAMNUMBER;
  *input=0;*use=MFSampleAllocatorUsage_UsesProvidedAllocator;return S_OK;
 }
};

struct Activate final: IMFActivate,Counted {
 LIFE
 QUERY(IMFActivate) ALSO(IMFAttributes) ENDQUERY
 Ref<IMFAttributes> a;
 Ref<Source> current;
 HRESULT init(){CHECK(MFCreateAttributes(a.out(),8));return a->SetGUID(MFT_TRANSFORM_CLSID_Attribute,sourceId);}
 STDMETHODIMP ActivateObject(REFIID id,void** p)override{
  NEED(p);*p=nullptr;Guard g(lock);
  if(!current.p){
   Ref<Source> src;src.p=new Source();
   CHECK(src->init(a.p));current.reset(src.p);
  }
  return current->QueryInterface(id,p);
 }
 STDMETHODIMP ShutdownObject()override{Guard g(lock);if(current.p)current->Shutdown();current.reset();return S_OK;}
 STDMETHODIMP DetachObject()override{Guard g(lock);current.reset();return S_OK;}
 // Delegate attribute storage to Media Foundation.
#define F(name,params,args) STDMETHODIMP name params override{return a->name args;}
 F(GetItem,(REFGUID k,PROPVARIANT* v),(k,v))
 F(GetItemType,(REFGUID k,MF_ATTRIBUTE_TYPE* t),(k,t))
 F(CompareItem,(REFGUID k,REFPROPVARIANT v,BOOL* y),(k,v,y))
 F(Compare,(IMFAttributes* other,MF_ATTRIBUTES_MATCH_TYPE t,BOOL* y),(other,t,y))
 F(GetUINT32,(REFGUID k,UINT32* n),(k,n))
 F(GetUINT64,(REFGUID k,UINT64* n),(k,n))
 F(GetDouble,(REFGUID k,double* n),(k,n))
 F(GetGUID,(REFGUID k,GUID* n),(k,n))
 F(GetStringLength,(REFGUID k,UINT32* n),(k,n))
 F(GetString,(REFGUID k,LPWSTR s,UINT32 cap,UINT32* n),(k,s,cap,n))
 F(GetAllocatedString,(REFGUID k,LPWSTR* s,UINT32* n),(k,s,n))
 F(GetBlobSize,(REFGUID k,UINT32* n),(k,n))
 F(GetBlob,(REFGUID k,UINT8* b,UINT32 cap,UINT32* n),(k,b,cap,n))
 F(GetAllocatedBlob,(REFGUID k,UINT8** b,UINT32* n),(k,b,n))
 F(GetUnknown,(REFGUID k,REFIID id,LPVOID* p),(k,id,p))
 F(SetItem,(REFGUID k,REFPROPVARIANT v),(k,v))
 F(DeleteItem,(REFGUID k),(k))
 F(DeleteAllItems,(),())
 F(SetUINT32,(REFGUID k,UINT32 n),(k,n))
 F(SetUINT64,(REFGUID k,UINT64 n),(k,n))
 F(SetDouble,(REFGUID k,double n),(k,n))
 F(SetGUID,(REFGUID k,REFGUID n),(k,n))
 F(SetString,(REFGUID k,LPCWSTR s),(k,s))
 F(SetBlob,(REFGUID k,const UINT8* b,UINT32 n),(k,b,n))
 F(SetUnknown,(REFGUID k,IUnknown* p),(k,p))
 F(LockStore,(),())
 F(UnlockStore,(),())
 F(GetCount,(UINT32* n),(n))
 F(GetItemByIndex,(UINT32 i,GUID* k,PROPVARIANT* v),(i,k,v))
 F(CopyAllItems,(IMFAttributes* other),(other))
#undef F
};

struct Factory final:IClassFactory,Counted{
 LIFE
 QUERY(IClassFactory) ENDQUERY
 STDMETHODIMP CreateInstance(IUnknown* outer,REFIID id,void** v)override{
  NEED(v);*v=nullptr;if(outer)return CLASS_E_NOAGGREGATION;
  Ref<Activate> item;item.p=new Activate();CHECK(item->init());
  return item->QueryInterface(id,v);
 }
 STDMETHODIMP LockServer(BOOL yes)override{if(yes)InterlockedIncrement(&instances);else InterlockedDecrement(&instances);return S_OK;}
};
API DllGetClassObject(REFCLSID cls,REFIID iid,void** p){
 NEED(p);*p=nullptr;if(cls!=sourceId)return CLASS_E_CLASSNOTAVAILABLE;
 Ref<Factory> f;f.p=new Factory();return f->QueryInterface(iid,p);
}
API DllCanUnloadNow(){return instances==0?S_OK:S_FALSE;}

// Called only by the signed-in user's receiver. All three calls run on its
// dedicated COM thread. Session lifetime removes the camera on process exit.
static IMFVirtualCamera* camera=nullptr;
static HANDLE writer=INVALID_HANDLE_VALUE;
static bool connected=false;
static HRESULT openPipe(){
 PSECURITY_DESCRIPTOR acl=nullptr;
 if(!ConvertStringSecurityDescriptorToSecurityDescriptorW(
    L"D:P(A;;GA;;;SY)(A;;GR;;;LS)(A;;GR;;;NS)(A;;GA;;;OW)(A;;GA;;;BA)",
    SDDL_REVISION_1,&acl,nullptr))return HRESULT_FROM_WIN32(GetLastError());
 SECURITY_ATTRIBUTES sa={sizeof(sa),acl,FALSE};
 writer=CreateNamedPipeW(pipeName,PIPE_ACCESS_OUTBOUND|FILE_FLAG_FIRST_PIPE_INSTANCE,
     PIPE_TYPE_MESSAGE|PIPE_READMODE_BYTE|PIPE_NOWAIT|PIPE_REJECT_REMOTE_CLIENTS,1,bytes*2,0,100,&sa);
 DWORD status=GetLastError();LocalFree(acl);
 return writer==INVALID_HANDLE_VALUE?HRESULT_FROM_WIN32(status):S_OK;
}
API PCRStart(){
 if(camera)return MF_E_INVALIDREQUEST;
 CHECK(CoInitializeEx(nullptr,COINIT_MULTITHREADED));
 HRESULT hr=MFStartup(MF_VERSION);
 if(FAILED(hr)){CoUninitialize();return hr;}
 hr=openPipe();
 if(SUCCEEDED(hr))hr=MFCreateVirtualCamera(MFVirtualCameraType_SoftwareCameraSource,
   MFVirtualCameraLifetime_Session,MFVirtualCameraAccess_CurrentUser,
   L"PC Remote Camera",sourceName,nullptr,0,&camera);
 if(SUCCEEDED(hr))hr=camera->Start(nullptr);
 if(FAILED(hr)){
  if(camera){camera->Shutdown();camera->Release();camera=nullptr;}
  if(writer!=INVALID_HANDLE_VALUE){CloseHandle(writer);writer=INVALID_HANDLE_VALUE;}
  MFShutdown();CoUninitialize();
 }
 return hr;
}
API PCRFrame(const BYTE* data,DWORD length){
 if(!camera||!data||length!=bytes)return E_INVALIDARG;
 if(!connected){
  BOOL ok=ConnectNamedPipe(writer,nullptr);DWORD e=ok?0:GetLastError();
  if(!ok&&e!=ERROR_PIPE_CONNECTED){if(e==ERROR_NO_DATA)DisconnectNamedPipe(writer);return S_FALSE;}
  ULONG client=0;if(!GetNamedPipeClientProcessId(writer,&client)||!client)return S_FALSE;
  connected=true;
 }
 DWORD n=0;
 if(!WriteFile(writer,data,length,&n,nullptr)){
  DWORD e=GetLastError();
  if(e!=ERROR_PIPE_BUSY){DisconnectNamedPipe(writer);connected=false;}
  return S_FALSE;
 }
 return n==length?S_OK:S_FALSE;
}
API PCRStop(){
 if(!camera)return S_FALSE;
 DisconnectNamedPipe(writer);CloseHandle(writer);writer=INVALID_HANDLE_VALUE;connected=false;
 HRESULT hr=camera->Stop();camera->Shutdown();camera->Release();camera=nullptr;
 MFShutdown();CoUninitialize();return hr;
}
extern "C" int _fltused=0;
extern "C" void __cdecl __security_init_cookie();
extern "C" __declspec(safebuffers) BOOL WINAPI Loader(HINSTANCE, DWORD event, void*){
 if(event==DLL_PROCESS_ATTACH)__security_init_cookie();
 return TRUE;
}
