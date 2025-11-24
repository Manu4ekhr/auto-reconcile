package usecase


type ConfigAccessor interface {
    GetAgentInDir() string
    GetVendorInDir() string
    GetAgentOutDir() string
    GetVendorOutDir() string
}